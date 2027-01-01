# SQL, schema and seed standards

The API embeds [`modules/api/internal/postgres/schema.sql`](../../modules/api/internal/postgres/schema.sql)
and [`seed.sql`](../../modules/api/internal/postgres/seed.sql) and applies them
idempotently on every boot. There is no separate migration runner yet, so boot
SQL must be safe to run repeatedly on production data.

## Non-negotiable rules

- **Never add destructive statements to boot SQL** (`DROP`, `TRUNCATE`,
  unconditional `DELETE`, dropping a column, rewriting player rows without
  preserving data). Player progress, wallets, custody and audit data are not
  test fixtures. The only exception is the explicitly approved retired-object
  cleanup block at the end of `schema.sql`, which drops tables from removed
  features with `DROP TABLE IF EXISTS` after any audit history has been
  absorbed into `ops.audit_journal`, and drops retired legacy columns with
  `ALTER TABLE ... DROP COLUMN IF EXISTS` after a production backup.
- Use `CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, `ALTER TABLE
  ... ADD COLUMN IF NOT EXISTS` and `ON CONFLICT DO NOTHING` (or explicit upsert
  for curated data).
- Seed statements may create/update curated menu and screen definitions, but
  must not overwrite operator/player state such as wallets, storage, polls,
  hearts ownership, profession databases or audit history.
- Keep schema and seed valid for both a fresh database and an already-seeded
  database; test both paths (the feature suite includes an already-seeded case).
- Audit/append-only tables must keep their triggers and constraints; do not
  disable them for convenience.

## Domain schemas

The `minecraft` database is split into ten domain schemas inside the same
database (`coins`, `ops`, `missions`, `shop`, `storage`, `hearts`,
`professions`, `guild`, `pets`, `content`). Joins and transactions still work
across domains, but every runtime query must schema-qualify its table
(`coins.wallets`, `shop.listings`, `storage.virtual_slots`, ...) — there is no
global `search_path`, because `coins.daily_claims` and `missions.daily_claims`
share the same table name. The top of `schema.sql` creates the schemas and
relocates/renames the legacy `public` tables once, idempotently, before the
`CREATE TABLE` statements. Trigger audit rows store `entity` as
`schema.table` (for example `storage.virtual_slots`).

## Curated data vs player data

| Kind | Examples | Boot behavior |
| --- | --- | --- |
| Curated configuration/menu data | `content.screens`, `content.screen_items`, `content.icons`, catalog rows, `ops.server_settings` defaults | Idempotent seed; preserve explicit operator values |
| Player/progression state | `coins.wallets`, `storage.virtual_slots`, `shop.listings`, `content.poll_votes`, `pets` ownership, heart owners, `ops.audit_journal` | Never reset or overwrite on boot |
| Operational flags | `ops.module_flags`, maintenance setting | Defaults only if absent; preserve explicit changes |

`ops.server_settings` values set by staff through `/ndsa` must survive a restart and
a seed run; code reading them should fall back to a code default when the row is
absent.

## Changing data shape

Because the service applies the embedded schema directly:

1. Add a backward-compatible schema change (`IF NOT EXISTS` / additive column)
   and ensure old and new code can tolerate the shape during rollout.
2. Backfill with an idempotent statement or an operator-reviewed one-off process
   run during an authorized window; never depend on a destructive reset.
3. Update domain queries/repositories and add tests for missing/null/legacy
   values.
4. Document any manual data operation in the relevant runbook and take a backup
   first. Do not run ad-hoc production SQL outside an authorized, documented
   operation.

## Audit and money invariants

- Wallets enforce a non-negative balance at the database level.
- Money, custody and vote mutations must be transactional and idempotent where
  retries are possible.
- Row-level audit triggers capture before/after changes for sensitive tables;
  new sensitive tables should be considered for the same protection.
- Query parameters are always bound values, never interpolated strings.
- Time-based rules use explicit timestamps/time zones and are testable with an
  injected clock where the domain supports it.

## Verification

Run the Go suite with Docker available:

```bash
cd modules/api
go test ./... -count=1
```

Add Gherkin scenarios for new behavior against a real Postgres database, and
inspect rendered Kustomize manifests if a ConfigMap seed/schema file changes in
`deploy/**` (outside normal docs/API work, follow repository ownership rules).
