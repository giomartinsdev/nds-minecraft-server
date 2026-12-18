> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Chests: which ones are born with the hopper locked

Runbook for the **ChestLockLite** hopper lock (third-party jar, 1.3.0), on
Enxada's production server (`f0431aea`). Panel times are in UTC.

## What the lock is

`plugins/ChestLockLite/locks.db` is SQLite and lives in the game container. The
`chest_locks` table has the `hopper_enabled` column (1 = hopper pulls/feeds, 0 =
does not).

The plugin creates the table with **`hopper_enabled INTEGER DEFAULT 1`** and the
INSERT for a new chest **does not pass the column**. That is: every chest is born
with the hopper unlocked, and that is how 137 chests from 22 owners turned into
an item conduit in an audit on 2026-12-08.

## What was applied (2026-12-08, server 13:26)

1. the 137 existing chests were set to `hopper_enabled = 0` (GUI command, already
   done beforehand — backup `locks.db.bak-hopper-20261208-1209`);
2. the **default for new ones** was inverted by a trigger, without changing the
   jar:

```sql
CREATE TRIGGER IF NOT EXISTS chest_locks_hopper_default
AFTER INSERT ON chest_locks
BEGIN
    UPDATE chest_locks SET hopper_enabled = 0 WHERE id = NEW.id;
END
```

The GUI toggle uses `UPDATE`, so the owner can still unlock the hopper whenever
they want. The trigger only decides the **initial state**: a new chest is born
locked.

## Why a trigger, and not the table default

SQLite does not have `ALTER COLUMN`, and recreating the table would touch a
third-party plugin's schema. The trigger is the only way to change the default
without touching the jar and without a restart — and it survives boot: the
plugin's `createTables()` uses `CREATE TABLE IF NOT EXISTS`, which does not
remove triggers.

## How to apply again (another server, restored database)

`/tmp/chest_hopper_default.py` does the whole swap: downloads the database,
applies the trigger, uploads it as `.next`, swaps the names, reloads, and checks.
It documents the two panel gotchas:

- `files/rename` is PUT, receives `{"root","files":[{"from","to"}]}` with names
  **relative to the root**; with an absolute path it responds 204 and **does not
  rename**;
- the plugin refuses `cl reload` from the console (`This command can only be used
  by players!`). What works is Essentials: **`sudo <player> cl reload`**.

## The gotcha that almost cost dearly

The plugin keeps the SQLite connection **open on the inode**. Renaming `locks.db`
does not close that connection: the plugin starts writing to the file that became
the backup, and every write fails with

```
[SQLITE_READONLY_DBMOVED] The database file has been moved since it was opened
```

That is why the order is: upload the `.next`, swap the names, and **immediately**
reload. Any window without the reload leaves the plugin unable to write. If the
reload does not happen, the script restores the names (rollback) before anything
else.

## Verifying

```bash
python3 /tmp/chest_hopper_default.py status   # counts and lists who has a hopper
```

The proof that the default was inverted is a chest created **after** the reload
being born with `hopper_enabled = 0` — the trigger merely existing is not enough.

```sql
select owner_name, x, y, z, hopper_enabled, created_at
from chest_locks where created_at > '<reload time>' order by created_at;
```

Measured on 2026-12-08, reload at server 13:26:

```
('Tio_Kau', -527, 132, -1470, 0, '2026-12-08 16:36:06')   <- blocked
```

Total afterward: 151 chests, 143 blocked / 8 unlocked (the 8 are toggles the
owners made or chests created in the minutes before the change).

## Rollback

The previous database is at `plugins/ChestLockLite/locks.db.bak-trigger-<stamp>`.
To revert **including the default**: rename the live one to `locks.db.new`, the
backup to `locks.db`, and run `sudo <player> cl reload` (same window, same rule:
immediate reload).
