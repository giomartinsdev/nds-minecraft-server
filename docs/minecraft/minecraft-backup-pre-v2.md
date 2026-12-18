> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Database backup before v2

Made on **2026-12-07 03:20 UTC**, before the server entered "v2" (coins,
rankings, virtual chest, polls, and shop starting from zero). The snapshot is a
frozen copy of the v1 state; clearing the player tables was executed afterward,
at **03:26 UTC** (see "Cleanup executed" below).

## Two layers, on purpose

| layer | where | size | what for |
|---|---|---|---|
| schema `backup_v1` | Postgres `minecraft` (cluster, `persistence`) | 461 MB | query without leaving the database; copy table by table back |
| logical dump (`pg_dump -Fc`) | VPS `/home/ubuntu/backups/` and Mac `~/Backups/minecraft/` | 36 MB | restore the whole database somewhere else |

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
application; the `minecraft-api` role has no privilege on it.

What is **not** here because it is not database: the world, `scoreboard.dat`,
`playerdata` (already reset), and NDSProfessions' `professions.db` (SQLite, it
lives on the game server). If v2 is going to reset professions, archive that file
separately.

## Dump files

```
/home/ubuntu/backups/minecraft-pre-v2-20261207T032020Z.dump
   sha256 fcc8f527eb6eb14229704f24f8120bfebe7f7b9f3886f36255567cf9821b6a87

/home/ubuntu/backups/minecraft-pre-wipe-20261207T032615Z.dump
   sha256 b5c67079002bc167b1cea9e3c13267267a1b08562aeb4b9392a12e12479ef80a

/home/ubuntu/backups/minecraft_dev-pre-v2-20261207T032020Z.dump
   sha256 31864bb8c89225ef42356c0b2ef39bd6e8e1ba79732d2b37a2fa9da23a5ef79c
```

`pre-wipe` is the exact state at the instant of the cleanup (server stopped,
72 MB); `pre-v2` is the earlier snapshot, with the corresponding `backup_v1`
schema.

Identical copy in `~/Backups/minecraft/` on the local machine (same checksums).
The dump is `custom format` (`-Fc`), 164 objects in the TOC — validated with
`pg_restore -l`.

## Checking

```bash
ssh ubuntu@168.138.135.6 '
  POD=$(sudo -n k3s kubectl -n persistence get pod -l app.kubernetes.io/name=postgres -o jsonpath="{.items[0].metadata.name}")
  U=$(sudo -n k3s kubectl -n persistence get secret postgres -o jsonpath="{.data.POSTGRES_USER}" | base64 -d)
  sudo -n k3s kubectl -n persistence exec $POD -- psql -U "$U" -d minecraft \
    -c "select * from backup_v1.snapshot_info" \
    -c "select count(*) from backup_v1.wallets"'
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

Whole database, into a new database (does not overwrite `minecraft`):

```bash
ssh ubuntu@168.138.135.6 '
  POD=$(sudo -n k3s kubectl -n persistence get pod -l app.kubernetes.io/name=postgres -o jsonpath="{.items[0].metadata.name}")
  U=$(sudo -n k3s kubectl -n persistence get secret postgres -o jsonpath="{.data.POSTGRES_USER}" | base64 -d)
  sudo -n k3s kubectl -n persistence exec $POD -- createdb -U "$U" minecraft_restore
  sudo -n k3s kubectl -n persistence exec -i $POD -- pg_restore -U "$U" -d minecraft_restore --no-owner \
    < /home/ubuntu/backups/minecraft-pre-v2-20261207T032020Z.dump'
```

A specific table, from the schema (after v2 has already reset):

```sql
BEGIN;
TRUNCATE public.wallets;
INSERT INTO public.wallets SELECT * FROM backup_v1.wallets;
COMMIT;
```

Sequences are not in `backup_v1`; if you restore tables with `serial`, run
`setval` from the highest restored id.
