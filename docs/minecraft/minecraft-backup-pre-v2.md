> **Note (historical):** this document records the pre-v2 migration snapshot
> (2026-12-07) from an earlier cluster layout. Paths and commands were adapted
> or genericized for this public repository; current backups live under
> `deploy/apps/prd/nds-minecraft-backup-whatsapp/`.

# Database backup before v2

Made on **2026-12-07 03:20 UTC**, before the server entered "v2" (coins,
rankings, virtual chest, polls, and shop starting from zero). The snapshot is a
frozen copy of the v1 state; clearing the player tables was executed afterward,
at **03:26 UTC** (see "Cleanup executed" below).

## Two layers, on purpose

| layer | where | size | what for |
|---|---|---|---|
| schema `backup_v1` | Postgres application database (cluster) | 461 MB | query without leaving the database; copy table by table back |
| logical dump (`pg_dump -Fc`) | operator workstation and offline backup storage | 36 MB | restore the whole database somewhere else |

The schema is the "hot" copy (it is in the same Postgres, subject to the same
disk); the dump is the copy outside the cluster. One does not replace the other.

## What the snapshot contains

`backup_v1` has the **33 tables** from `public` copied with
`CREATE TABLE (LIKE ... INCLUDING ALL)` + `INSERT ... SELECT`, in a
`REPEATABLE READ` transaction (consistent snapshot even while the database is
receiving writes):

- **408,192 rows** in total;
- `backup_v1.snapshot_info` records date, origin, and totals;
- each table's count was checked against `public` in the same transaction —
  a divergence aborted everything.

The backup tables have **no** FKs or triggers (`LIKE` does not copy them), so
touching them does not touch `public`. The schema is not used by the
application; the API database role has no privilege on it.

What is **not** here because it is not database: the world, `scoreboard.dat`,
`playerdata` (already reset), and NDSProfessions' `professions.db` (SQLite, it
lives on the game server). If v2 is going to reset professions, archive that file
separately.

## Dump files

The operator kept three `custom format` dumps outside the repository:

- `minecraft-pre-v2-<timestamp>.dump` — earlier snapshot, matching the
  `backup_v1` schema;
- `minecraft-pre-wipe-<timestamp>.dump` — exact state at cleanup time, server
  stopped;
- `minecraft_dev-pre-v2-<timestamp>.dump` — development database copy.

Validate any dump with `pg_restore -l` and keep checksums in restricted
operator storage; do not commit dump files, paths or checksums to the public
repository.

## Checking

Use the cluster role/cluster credentials from your secret manager without
printing them. Generic SQL check:

```sql
SELECT * FROM backup_v1.snapshot_info;
SELECT count(*) FROM backup_v1.wallets;
```

## Cleanup executed (03:26 UTC)

Game server stopped, a single `TRUNCATE` (57 ms) on the player tables:

- **coins/rewards**: `wallets`, `daily_claims`, `welcome_bonuses`,
  `mission_baselines`, `mission_claims`
- **ranking**: `player_stats`
- **market**: `shop_listings`, `shop_shelf`, `shelf_state`, `sales`
- **virtual chest**: `storage_slots`, `storage_state`
- **polls/votes**: `polls`, `poll_options`, `poll_votes`
- **inbox**: `inbox_reads`
- **old town-hall shop**: `special_purchases`, `special_shop_balance`,
  `treasury`, `treasury_payouts`
- **NDSHearts**: `nds_hearts_owners`, `nds_hearts_progress`,
  `nds_hearts_cooldowns`

Kept on purpose:

- **UI/config**: `screens`, `screen_items`, `ui_icons`, `server_settings`,
  `module_flags`, `dev_bootstrap`
- **old shop config** (inert, no code reads it): `special_shop_items`,
  `special_shop_overrides`
- **financial history**: `pix_transfers` (0 rows at the time)
- **trail**: `audit_journal` (274,201 rows, append-only) — preserves what
  happened in v1
- **snapshot**: `backup_v1`

Verified by count (23 tables at zero) and via the API with the server back up:
`/v1/wallets`, `/v1/storage`, `/v1/shelf`, and `/v1/announcements` empty,
`/v1/nds-hearts/owners` 200, boot without errors.

## Restoring

Whole database, into a new database (does not overwrite the live database):
run `createdb` and then `pg_restore -d <new-db> --no-owner <dump-file>` using a
matching Postgres client version. Keep the dump file outside the repository.

A specific table, from the schema (after v2 has already reset):

```sql
BEGIN;
TRUNCATE public.wallets;
INSERT INTO public.wallets SELECT * FROM backup_v1.wallets;
COMMIT;
```

Sequences are not in `backup_v1`; if you restore tables with `serial`, run
`setval` from the highest restored id.
