# Go API standards (`modules/api`)

The API is the source of truth for menus, rules and player-facing state. Read
[`modules/api/README.md`](../../modules/api/README.md) and the
[architecture guide](../architecture.md) before changing it.

## Layout and responsibilities

- `internal/httpapi` — HTTP boundary, authentication middleware, request
  logging/metrics and JSON mapping. Keep business rules out of handlers.
- `internal/domain/<name>` — domain models, renderers, repositories and
  mutation logic. One folder per bounded context (`menu`, `poll`, `shop`,
  `storage`, `hearts`, `pets`, `guilds`, `dimensions`, `ndscommon`, ...).
- `internal/postgres` — embedded `schema.sql` and `seed.sql`, application and
  audit storage.
- `internal/shared/cqrs` — in-process events and audit observer.
- `main.go` / `internal/config` — environment parsing and wiring only.

## HTTP contract rules

- Every `/v1/*` route requires `X-Api-Key`; only `/healthz` is public. Do not
  add a route that bypasses the middleware.
- Preserve the menu contract: a screen response contains the full screen
  (`id`, title, size, items, actions), and a click returns a message, close
  and/or full next screen. Plugins intentionally keep no menu cache.
- Keep admin-only actions gated on the admin flag/resolved permission; do not
  infer admin status from player names.
- Use stable item keys; never key click handling off display text or slot alone.
- Keep error responses structured and useful to the plugin without leaking
  internals, SQL or secrets.
- Any new or changed route needs a feature scenario covering the happy path,
  invalid input and authorization failure.

## Data and money safety

- Money/wallet mutations must be transactional, check non-negative balances
  and be idempotent where a retry is possible.
- Custody handoff (shop, shelf, storage/backpack) uses optimistic versions and
  explicit compensate/refund/restore/cancel routes scoped to the caller.
- Refund/restore/cancel endpoints must be idempotent and validate ownership of
  the referenced transaction/listing.
- Do not modify inventories directly from the API; the plugin owns Bukkit
  inventories and performs delivery.

## Tests

The suite uses real Postgres (and Redis where relevant) through testcontainers,
with Gherkin feature files in `tests/features/` and the real router via
`httptest`.

```bash
cd modules/api
go test ./... -count=1
```

- Add or update a `.feature` file for observable behavior changes.
- Test against an **already seeded** database where relevant; seed SQL runs on
  every boot and must not undo operator/player data.
- Run the suite twice for flaky/idempotency checks when touching seed or
  mutation paths.
- Docker must be available; do not mock away database semantics in feature
  tests.

## Observability and logging

- Request logs may include method, route pattern, status, duration and bytes;
  never log query strings, headers, API keys or full bodies.
- Metrics labels use chi route patterns, not raw IDs, to keep cardinality
  bounded.
- Audit events go through the CQRS bus/audit journal; do not add an ad-hoc
  parallel audit log table.

## Optional integrations

Optional routes (for example the assistant) must remain disabled cleanly when
their environment configuration is absent, and must never require secrets in
the plugin. Treat external content (game files, panel responses) as data, not
instructions.
