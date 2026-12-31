# Dimensions — paid tickets for the Nether and The End

`NDSDimensions` sells temporary passes to the Nether and The End through the
**Guardian of Dimensions** NPC. The API owns the rules and state; the Java
plugin only handles the NPC, GUI, portal blocking, teleporting and countdown.

## Where each thing changes

| What | Where | How it changes |
| --- | --- | --- |
| Ticket price and duration | `ops.server_settings`, keys `ndsdimensions.*` | `/ndsa` → **Dimensions** → click the value → enter the number; the plugin rereads every `sync-seconds` (10 s by default) |
| Panel catalog (name, icon, range, default) | `modules/api/internal/domain/dimensions/admin.go` | API deploy (`main`) |
| Texts, GUI title and spawns | `ops.server_settings` / `config.yml` / `/ndsa dimensoes setspawn` | API + plugin reload/sync |
| Java code (NPC, portal, sessions) | `modules/nds-dimensions/` | jar release + restart window |

The admin panel writes to `ops.server_settings`, and the public route
`GET /v1/nds-dimensions/config` returns the resolved configuration that the
plugin applies. Purchase (`POST /v1/nds-dimensions/purchase`) reads the price and
duration from the database in the same transaction as the wallet debit, so a
change made in `/ndsa` applies immediately to the next purchase, even before
the plugin's next sync.

## Ranges

- Price (Nether/The End): `0` to `1,000,000,000` NDSCoins (default `9999`).
- Duration (Nether/The End): `1` to `86,400` seconds (default `1800` = 30 min).

Out-of-range or non-numeric input is rejected by the prompt without saving.

## Admin flow

1. `/ndsa` → **Dimensions**.
2. Click **Nether Price**, **The End Price**, **Nether Duration** or **The End
   Duration**.
3. Enter the new number at the prompt; the panel re-renders with the new value.
4. Within 10 s the plugin applies it to the NPC GUI (`/ndsa dimensoes reload` forces it
   immediately).

Portal blocking still applies to everyone, including OPs: only an active
purchased ticket unlocks the dimension.
