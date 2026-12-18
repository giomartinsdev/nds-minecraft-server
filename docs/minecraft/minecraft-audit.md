> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Audit journal

Every **custody** mutation (`storage_slots`, `shop_shelf`, `shop_listings`),
**money** (`wallets`, `treasury`, `treasury_payouts`, `daily_claims`,
`special_purchases`), **vote** (`poll_votes`), and **operational state**
(`module_flags`, `sales`) mutation writes a row to `audit_journal`. Every domain
event published on the bus writes to the SAME table, with `source = 'event'`.

None of this depends on the code remembering: Postgres is the writer, via
trigger.

## Why in the database

`storage.Repo.Trim` corrects a deposit with

```sql
UPDATE storage_slots SET qty = $2 WHERE id = $1
```

This **overwrites** the quantity. An application-written log would need to
record the previous value in each of the four paths (deposit, withdraw, restore,
correct), and a new path that forgot would stay invisible. The trigger sees the
whole row before and after, so the `64` that the `UPDATE` discarded stays in the
journal.

## One table, three origins

| question | `source` | what the row stores |
|---|---|---|
| what the row looked like at 3:05 | `trigger` | complete `before` / `after` |
| who did what, and when | `event` | `actor_uuid`, `payload` |
| a flow that is neither row nor event | `app` | `actor_uuid`, `payload` |

`entity` says what it is about: the table (`trigger`), the event name (`event`),
or the action (`app` — `SYNC`, `SHELF_SYNC`, `set`, `reset`, `reset_all`).

Previously there were FOUR tables (`audit_journal`, `event_journal`,
`storage_audit_log`, `ui_icons_audit`). The three smaller ones were copied into
`audit_journal` in the boot that dropped them. Four answers to "what happened"
is one more than anyone can reconcile: on the day two disagreed, nobody would
know which one counts.

`before`/`after` store the whole row in JSONB, including `item_data` (the
opaque item payload). It is possible to reconstruct the item, not just count it.

## Reconstructing a player's chest at an instant

```sql
-- State of each slot at 03:47 on 11/17, reconstructed from the journal.
SELECT row_key,
       after->>'slot'      AS slot,
       after->>'material'  AS material,
       after->>'item_name' AS item,
       (after->>'qty')::int AS qty
  FROM (
    SELECT row_key, after,
           row_number() OVER (PARTITION BY row_key ORDER BY id DESC) AS pos
      FROM audit_journal
     WHERE source = 'trigger'
       AND entity = 'storage_slots'
       AND actor_uuid = '<player-uuid>'
       AND at <= '2026-11-17 03:47:00-03'
  ) t
 WHERE pos = 1
   AND after->>'removed_at' IS NULL
 ORDER BY (after->>'slot')::int;
```

`qty` is the value **at that instant**, even when a later `Trim` overwrote it in
the live table.

## Finding who deposited

```sql
SELECT at, entity AS event, payload->>'ItemName' AS item, payload->>'Qty' AS qty,
       payload->>'Slot' AS slot
  FROM audit_journal
 WHERE source = 'event'
   AND entity = 'storage.item_stored'
   AND actor_uuid = '<player-uuid>'
 ORDER BY at DESC;
```

## Reverting a mutation

```sql
-- What the transaction changed together (same commit = same txid).
SELECT id, source, entity, op, row_key, before, after
  FROM audit_journal
 WHERE txid = <txid>
 ORDER BY id;
```

To undo, `after` → `before` in that table. The journal is append-only: the fix
enters as a new row, with `op = 'UPDATE'` and `before` equal to the `after` you
are undoing.

## Known limits

- **Actor.** `audit_journal.actor_uuid` is the row's owner in `trigger` rows,
  not who clicked. A table without a player column (`module_flags`) records the
  change without an author; the author is in the `source = 'event'` row, when
  the flow publishes an event. In `app` rows the actor is whoever ran the flow
  (the admin who changed the icon, the player who synced the chest).
- **Volume.** `screens`, `screen_items`, `special_shop_items`,
  `special_shop_overrides` (rewritten by the seed on every boot), `player_stats`,
  and `inbox_reads` are **not** audited: they would fill the journal with boot
  and profile noise, hiding what matters.
- **`poll_votes` without `row_key`.** The row has no `id` or `player_uuid`: the
  trigger's key chain finds nothing and writes `row_key = ''`. The row still
  says **who** (`voter_uuid`/`voter_name`), what changed, and when; you just
  cannot group by key without `(before->>'poll_slug', before->>'voter_uuid')`.
- **`poll.vote_cast` without a name.** The event carries `VoterUUID` and not
  `VoterName`, so `audit_journal.actor_name` is empty for it. The name exists in
  the `trigger` row for the same vote (`source = 'trigger'`, `entity =
  'poll_votes'`) — measured: 6 events, 6 without a name; 3 audit rows with a
  name.
- **PITR.** `archive_mode=off`. The journal covers what went through the
  database; a disaster that loses the database still loses up to 24h (daily
  backup at 03:00 UTC).
- **Immutable by trigger.** `UPDATE`/`DELETE` on `audit_journal` are refused for
  all three origins. In production, nothing removes rows. Tests use `TRUNCATE`,
  which does not go through the row trigger.

## Where it is in the code

- `modules/api/internal/postgres/schema.sql` — the table, the migration of the
  three old ones, the `audit_journal_write()` function, and the triggers.
- `modules/api/internal/domain/journal/journal.go` — bus observer that writes
  `source = 'event'`.
- `modules/api/internal/shared/cqrs/bus.go` — `Observe`, the hook that sees
  every event without a per-type list.
- `modules/api/internal/domain/storage/repo.go`,
  `internal/domain/shelf/repo.go`, `internal/domain/icon/repo.go` — the
  `source = 'app'` writes.
- `modules/api/tests/features/audit.feature` — 16 scenarios.
- `modules/api/tests/features/audit_single_table.feature` — 9 scenarios for the
  single table.
