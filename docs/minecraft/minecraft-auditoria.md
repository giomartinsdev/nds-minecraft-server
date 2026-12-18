# World auditing (CoreProtect)

Runbook for the panel server's block log. Written after the 2026-12-10 incident:
two TNTs in the spawn church, the bride killed, and the ring stolen from a chest
— and **none** of those things was answerable with `latest.log`, because the
Paper log does not record blocks or chest transactions.

CoreProtect closes that gap: it records who placed/broke each block, who lit
TNT, who opened a chest and what they took/put in it, deaths with killer, chat,
commands, and sessions. And it allows undo (`/co rollback`) — the part the Paper
log never provided.

## 1. Decisions (and why)

| Decision | Value | Reason |
|---|---|---|
| Plugin | **CoreProtect CE 25.0** | Supports Paper 26.3; it is the standard block log, with rollback |
| Database | **SQLite** (`database.db`) | The server's heap **is** the container limit: no room for DuckDB's native buffer (see 1.1) |
| Installation | **server stopped** | A new plugin does not go into our jars' hot reload |
| Retention | **60 days**, weekly purge | CoreProtect's `auto-purge` is exclusive to the Patreon build; in CE the purge is manual/scheduled |
| Permission | `op` (plugin default) | Only the 4 ops see history; new staff come in via LuckPerms |

### 1.1 Why SQLite and not DuckDB

CoreProtect 25 uses DuckDB by default, with `duckdb-memory-limit: 512MB` of
**native** memory, outside the JVM heap. On this server that does not fit:

```
/spark health (2026-12-10 21:13)
  heap:        used 4.9 GB / max 7.0 GiB
  non-heap:    used 0.7 GB
  container:   memory limit 7168 MB = 7516192768 bytes
  heap max:                         = 7516192768 bytes   ← same number
```

The egg passes `-Xmx7G` and the cgroup limit is also 7 GiB: the max heap takes
up the whole container. Any native library (DuckDB, JNI, compression) takes
memory from a place where there is no slack — and `oom_disabled: true` means the
container is not killed by the OOM killer, but rather that allocation fails
inside the JVM.

SQLite uses a few native MB, the database stays in a single file, and for 20–30
players the volume is comfortable. The price: a larger file and slower lookups
than DuckDB — acceptable. If one day the plan gets more memory (or `-Xmx` goes
down), `/co migrate-db duckdb` migrates with validation, without losing history.

## 2. Installing

Only in a window with the owner directing the conversation (rule 1 of
`minecraft-ops-painel.md`). The script does the tedious part and checks every
step.

```bash
# 1. check: state, jar, sha256, recent backup. Changes NOTHING.
tools/ndshot/nds-coreprotect-install.sh --check

# 2. actual installation (stops and starts the server)
tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei --announce 120
```

`--install` does, in this order:

1. requires a backup with `is_successful: true` less than 120 min old (otherwise
   aborts);
2. announces in chat (`--announce 120` = 2 min countdown);
3. stops the server and waits for `offline` (4 min limit);
4. uploads the jar and the config **with the server stopped**;
5. downloads both back and compares byte by byte with `cmp`; different = server
   stays stopped and the script exits with an error;
6. starts the server, waits for `Done (`, checks the CoreProtect lines in the
   log and the `database.db` in `/plugins/CoreProtect/`;
7. runs `co status` in the console and shows the response.

The jar comes **pinned** in the script (`CoreProtect-CE-25.0.jar`, sha256
`830ae2ed…c06fed`, from Modrinth) and is downloaded if not present in
`~/Downloads/nds-coreprotect/`. Changing versions = changing the 3 constants at
the top of the script, never a stray `curl` on the server.

### 2.1 Smoke test (2 min, right after boot)

As an op, at spawn:

```text
place any block                      # must show up as "placed" in /co l
/break the block
/co l r:5 t:2m                      # your name on both lines
/co i                               # inspector on; click a chest and see the history
```

If `/co l` comes back empty with the server running, check `/co status` and the
log: `plugins/CoreProtect/config.yml` may have ended up with `block-place: false`
(manual edit) — the default is `true`.

### Undoing the installation

```bash
tools/ndshot/nds-coreprotect-install.sh --rollback --sim-eu-sei
```

It stops the server, **renames** the jar to `/plugins/CoreProtect-CE-25.0.jar.failed-<date>`
and starts again. `plugins/CoreProtect/` (config + database) is **not** touched:
it is player data, and going back is just renaming the jar back.

## 3. Permission

The plugin ships with `coreprotect.lookup`, `coreprotect.inspect`,
`coreprotect.rollback`, etc. at `default: op`. The current ops (`CAP_y_`,
`UkesleyJ`, `Thiagooxsila`, `MedidorStats`) can already use it.

`/co` itself (`coreprotect.co`) is `default: true` — anyone can type it, but
without `coreprotect.lookup` the answer is "no permission". If you want staff
without rollback:

```text
/lp group moderador permission set coreprotect.lookup true
/lp group moderador permission set coreprotect.inspect true
/lp group moderador permission set coreprotect.lookup.container true
/lp group moderador permission set coreprotect.lookup.block true
/lp group moderador permission set coreprotect.lookup.chat true
# DO NOT grant coreprotect.rollback / coreprotect.restore / coreprotect.purge
```

## 4. How to investigate (the 12/10 case answered now)

In game, as an op:

```text
/co i                              # turns on the inspector: click a block and see its history
/co l r:20 t:2h a:block            # blocks placed/broken in the last 2h within a radius of 20
/co l u:Jherson13 a:block r:30 t:3h
/co l i:tnt t:1d                   # everything involving TNT in the last day (block and item)
/co l a:container u:nalaura_vet t:3h   # what the bride took/put in chests
/co l a:container r:10 t:2h #summary   # summary by player near you
/co l u:Tio_Kau t:1h a:kill        # deaths caused
/co l u:Tio_Kau t:1h a:command     # commands (includes /msg)
```

To undo a grief:

```text
/co rb u:Fulano t:1h r:30 #preview   # shows what would be reverted, without touching the world
/co rb u:Fulano t:1h r:30            # applies
/co rs u:Fulano t:1h r:30            # undoes the rollback, if you made a mistake
/co undo                             # reverses the last rollback/restore
```

`#tnt` as a user shows up in `u:`: a TNT explosion has author `#tnt`, and the
igniter (who used flint and steel) shows up as `a:click`. Crossing the two, the
"who set it off" stops being a guess.

## 5. Retention and disk

- Panel limit: **30 GB**, usage on 12/10 21:00: **10.8 GB**.
- CoreProtect CE **does not have** `auto-purge` (that is Patreon). The purge is
  scheduled.
- Estimate with the current config (water/lava flow, leaves, sculk, hopper→hopper
  disabled): **10–30 MB/day**; 60 days ≈ **0.6–1.8 GB**. Measure for real with
  `/co status` after a week and adjust.
- The panel's hourly backup grows along with it (the database goes into the
  tar). If it becomes a problem, `duckdb-file`/`sqlite-file` move the database
  out of `plugins/CoreProtect/` — **do not do it without deciding first**,
  because then the history stops following the world backup.

Schedule (Monday, 05:00 BRT):

```text
co purge t:60d
```

There is already an automation created and **paused** — `CoreProtect purge 60d (seg 05:00
BRT)`. Activate it (`automation resume`) only after the plugin is installed and
responding. It sends the command via the panel's `POST /command`, with no model
and without printing the token.

Run it from the console (the panel accepts `POST /command`). It only deletes
data older than 24h when it comes from the console, so 05:00 with an empty
server is safe. The command runs in the background and does not stall the tick.

## 6. Limits (what CoreProtect does not see)

- **Packet editing** (Axiom, `/setblock` from plugins that do not fire events)
  may not be logged. WorldEdit is supported (`softdepend`), including bulk.
- **Before installation** there is no history: the database starts empty.
- **Rollback is not backup**: `#preview` first, and the hourly backup remains the
  real safety net.
- Chat and commands are recorded (that is what made it possible to reconstruct
  the TNT plan). Warn the players; if one day that becomes a problem,
  `player-messages: false` / `player-commands: false` in `config.yml` + `/co
  reload`.

## 7. Files

| path | contents | losing it means |
|---|---|---|
| `/plugins/CoreProtect-CE-25.0.jar` | the plugin | no new log until reinstalling |
| `/plugins/CoreProtect/config.yml` | config (versioned copy at `tools/ndshot/coreprotect/config.yml`) | reverts to default on next boot |
| `/plugins/CoreProtect/database.db` | **the history** | old investigations and rollbacks lost |

`config.yml` and `database.db` go into the panel's hourly backup like any other
player data.
