# Stopping all of NDS: one-button maintenance

There is a switch ABOVE the modules: `/ndsa` → **Modules** → first row,
**"NDS online"**. One click stops NDS; the same click brings it back.

## What "stopped" means

- Every player menu responds with the **"NDS under maintenance"** screen (a
  barrier, no data from the requested screen). No line from any module is read
  from the database.
- Every player click — including one from a menu that was already open, and a
  prompt answer typed in chat — responds
  "&cO NDS está em manutenção. Volte em instantes.".
- **The admin is not stopped.** The panel (`/ndsa`) keeps opening normally, and
  it is through it that you turn it back on. Locking the admin along with the
  players would turn a maintenance into an outage that only an SQL console could
  undo.
- Nothing is deleted: `ops.module_flags` stays exactly as it was, and turning it back
  on restores all screens on the next open.

## Where the state lives

`ops.server_settings`, key `maintenance`, value `on` or `off`. **No row = online** —
a new database is never born in maintenance. The audit journal records the change
(the `ops.server_settings` trigger), with the event's author.

## When to use it

- **API rollout** (`dev` → `main`): stop → let the message reach the players →
  push → check the new pod → turn it back on.
- **Maintenance window** in which no menu should open (large schema change,
  import, data fix).

## Stopping on an OLD version of the API

The master switch (`ops.server_settings.maintenance`) only works after the API that
reads it is live. To stop before that — or if the panel is unreachable — use what
the old version already understands: **turn off all modules in
`ops.module_flags`**:

```sql
-- stop
INSERT INTO ops.module_flags (module, enabled)
SELECT m, false
FROM unnest(ARRAY['poll','shop','storage','shelf','voice','statistics',
                  'professions','ledger','inbox','hearts','pix','ndscoin',
                  'guilds','notifications']) AS m
ON CONFLICT (module) DO UPDATE SET enabled = false, updated_at = now();

-- turn back on (restores the state the admin had before)
-- keep the snapshot BEFORE stopping: SELECT module, enabled FROM ops.module_flags;
```

The modules screen (`admin_modules`) remains accessible to the admin on both
paths: it is the `toggles` module, which has no switch.

## Difference from "module off"

| | module off (`ops.module_flags`) | NDS stopped (`maintenance`) |
|---|---|---|
| Scope | that module's screens and clicks | all player screens and clicks |
| What the player sees | the module screen with "Module disabled" | the "NDS under maintenance" screen |
| Admin | sees the same notice (can turn it back on in Modules) | enters normally |
| State stored | per module | one, above all of them |
