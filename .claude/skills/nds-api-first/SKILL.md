---
name: nds-api-first
description: Use when a Nascer do Sol menu, screen, text, price, rule, poll, shop item, guild, notification, pet, dimension or mount setting needs to change. Decides whether the change is API/Postgres data or a plugin rebuild, then implements and tests it at the API layer without restarting the game server.
---

# Skill: change menus and rules at the API layer

Full guides: [`docs/agents/go-api.md`](../../../docs/agents/go-api.md),
[`docs/agents/sql-migrations.md`](../../../docs/agents/sql-migrations.md),
[`docs/minecraft/minecraft-hot-reload.md`](../../../docs/minecraft/minecraft-hot-reload.md),
and [`docs/security.md`](../../../docs/security.md).

## Start by classifying the change

- **Data/rule** (screen layout, text, icon, slot, price, toggle, poll, guild
  tag palette, notification, dimension/mount setting, shop/rule value): change
  `modules/api` — usually `internal/domain/<name>` and/or
  `internal/postgres/seed.sql`.
- **Execution** (damage event, block break/place, chest inventory, sounds,
  sidebar tick, voice command, HUD): it belongs in the owning Paper plugin; use
  the `nds-hot-reload` skill.
- Never rebuild a plugin jar or restart Paper for a change that is only data.

## API-first workflow

1. Locate the domain under `modules/api/internal/domain/` and the rendering or
   mutation route in `internal/httpapi`. Read its `README.md`/tests first.
2. If the value is operator-editable, store/read it in `server_settings` with a
   code fallback and a validated range; do not hard-code it in the plugin.
3. If it is curated menu content, update `seed.sql` idempotently (`ON CONFLICT`
   / `INSERT ... SELECT ... WHERE NOT EXISTS`) and keep curated vs. player data
   separate. Never reset wallets/custody/progress.
4. Add or update a Gherkin scenario under `modules/api/tests/features/*.feature`
   covering the behavior and an already-seeded database.
5. Run with Docker available:
   ```bash
   cd modules/api
   go test ./... -count=1
   go test ./tests/ -count=1
   ```
   Run the feature suite twice when touching seed or mutation paths.
6. For plugin-visible contract changes (new action/field/route), update the
   Java plugin consumer and its tests in the same change; keep the click
   contract (full screen responses, stable item keys, admin flag).
7. Deploy only through the `dev` → `main` pipeline; menu changes enter the API
   without a game restart.

## Safety checks

- `/v1/*` requires `X-Api-Key`; only `/healthz` is public.
- Admin routes/actions require the plugin-verified admin flag.
- Wallet operations are transactional/non-negative; refund/restore/cancel routes
  are idempotent and caller-scoped.
- Never log query strings, headers, keys or player-sensitive data.
- Do not commit production URLs, panel IDs, player names or secrets; use
  placeholders in docs/tests.
