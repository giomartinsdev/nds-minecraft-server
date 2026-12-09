// Package cqrs is a small in-process command/query bus with domain events.
//
// Commands and queries are plain structs. A handler is registered for the exact
// type and receives it back typed, so no code ever deals with `any` except the
// bus itself. Events are published after a handler succeeds and are handled
// synchronously; a failing subscriber is logged and never fails the command —
// an audit log must not break a vote.
package cqrs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"
)

// Event is something that already happened, in the past tense.
type Event interface {
	// Name is the stable event name used in logs and subscriptions.
	Name() string
	// OccurredAt is when the event was produced.
	OccurredAt() time.Time
}

// Outcome is what every handler returns: the result the transport cares about
// plus the events produced while producing it.
type Outcome struct {
	Result any
	Events []Event
}

// Handler is the generic shape of a registered command or query handler.
type Handler func(ctx context.Context, message any) (Outcome, error)

// Subscriber handles one event type.
type Subscriber func(ctx context.Context, event Event) error

// Bus routes messages to handlers and events to subscribers.
type Bus struct {
	log      *slog.Logger
	handlers map[reflect.Type]Handler
	subs     map[reflect.Type][]namedSubscriber
	// observers see EVERY event, whatever its type. They exist for a sink that
	// must not be edited when a new event is added — the audit journal is one:
	// a per-type subscription would have to be extended for each new event, and
	// the event that was forgotten would be the one nobody could audit.
	observers []namedObserver
}

type namedObserver struct {
	name string
	fn   func(ctx context.Context, event Event) error
}

type namedSubscriber struct {
	name string
	fn   Subscriber
}

// NewBus creates an empty bus.
func NewBus(log *slog.Logger) *Bus {
	return &Bus{
		log:      log,
		handlers: make(map[reflect.Type]Handler),
		subs:     make(map[reflect.Type][]namedSubscriber),
	}
}

// Query registers a query handler. Registering the same type twice is a
// programming error and panics at boot, where it is cheap to see.
func Query[Q any](bus *Bus, fn func(ctx context.Context, query Q) (Outcome, error)) {
	register(bus, fn)
}

// Command registers a command handler.
func Command[C any](bus *Bus, fn func(ctx context.Context, command C) (Outcome, error)) {
	register(bus, fn)
}

func register[M any](bus *Bus, fn func(ctx context.Context, message M) (Outcome, error)) {
	key := reflect.TypeOf((*M)(nil)).Elem()
	if _, exists := bus.handlers[key]; exists {
		panic(fmt.Sprintf("cqrs: handler already registered for %s", key))
	}
	bus.handlers[key] = func(ctx context.Context, message any) (Outcome, error) {
		typed, ok := message.(M)
		if !ok {
			return Outcome{}, fmt.Errorf("cqrs: %s handler received %T", key, message)
		}
		return fn(ctx, typed)
	}
}

// Send dispatches a command or query and publishes whatever events it produced.
func (b *Bus) Send(ctx context.Context, message any) (Outcome, error) {
	key := reflect.TypeOf(message)
	handler, ok := b.handlers[key]
	if !ok {
		return Outcome{}, fmt.Errorf("cqrs: no handler for %s", key)
	}
	outcome, err := handler(ctx, message)
	if err != nil {
		// A failed handler publishes nothing: subscribers must never observe a
		// half-applied change.
		return Outcome{}, err
	}
	b.Publish(ctx, outcome.Events...)
	return outcome, nil
}

// Subscribe listens to one event type. The name identifies the subscriber in
// logs, so a broken listener is attributable.
func Subscribe[E Event](bus *Bus, name string, fn func(ctx context.Context, event E) error) {
	key := reflect.TypeOf((*E)(nil)).Elem()
	bus.subs[key] = append(bus.subs[key], namedSubscriber{
		name: name,
		fn: func(ctx context.Context, event Event) error {
			typed, ok := event.(E)
			if !ok {
				return fmt.Errorf("%s: expected %s, got %T", name, key, event)
			}
			return fn(ctx, typed)
		},
	})
}

// Observe registers a listener for EVERY event. It exists for a sink that must
// not be edited when a new event type appears (the audit journal): a per-type
// subscription is a list to keep in sync, and the event nobody added is the one
// that goes unaudited.
func Observe(bus *Bus, name string, fn func(ctx context.Context, event Event) error) {
	bus.observers = append(bus.observers, namedObserver{name: name, fn: fn})
}

// Publish delivers events to their subscribers. Delivery never returns an
// error: a subscriber failure is logged and skipped so the caller (a click, a
// boot step) keeps its result.
func (b *Bus) Publish(ctx context.Context, events ...Event) {
	for _, event := range events {
		if event == nil {
			continue
		}
		for _, sub := range b.subs[reflect.TypeOf(event)] {
			if err := sub.fn(ctx, event); err != nil && !errors.Is(err, context.Canceled) {
				b.log.Error("event subscriber failed",
					"subscriber", sub.name, "event", event.Name(), "error", err)
			}
		}
		for _, observer := range b.observers {
			if err := observer.fn(ctx, event); err != nil && !errors.Is(err, context.Canceled) {
				b.log.Error("event observer failed",
					"observer", observer.name, "event", event.Name(), "error", err)
			}
		}
	}
}
