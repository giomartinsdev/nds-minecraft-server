# Central domain settings

The **Central de domínio** page is a dedicated screen in the `/ndsa` admin hub
for changing rules that used to live only in Java plugin config files or in
isolated admin controls. Taxes, currency, hearts rules, profession rules and
lightweight server switches are stored in `ops.server_settings` and resolved by the
same Go catalogue.

- Screen: `admin_domain`, rendered by `modules/api/internal/domain/domainconfig`.
- Admin hub door: `/ndsa` slot `12`, key `ndsa.domain`.
- Endpoint: `GET /v1/nds-domain/config` (API key required, same as every `/v1`
  route).
- Storage: `ops.server_settings`; every write is captured by the
  `ops.audit_journal` trigger.
- API deploy only: the screen, prompts, validation, endpoint and published
  values roll out from `modules/api`; the game server does not restart.

## What can be edited

Each row belongs to the catalogue in
[`modules/api/internal/domain/domainconfig/settings.go`](../../modules/api/internal/domain/domainconfig/settings.go).
The catalogue owns the display label, group, icon, type, default and accepted
range. Prompts canonicalize values before writing:

- integers and decimals accept a comma as decimal separator (`0,25` -> `0.25`);
- booleans accept `sim`, `nao`, `true`, `false`, `1`, `0`, `on`/`off` and
  display as `Ligado`/`Desligado`;
- an invalid or out-of-range answer is refused without writing anything.

| Group | Keys |
| --- | --- |
| Economy | `shop.tax_percent` |
| Currency | `ndscoin.welcome_amount` |
| Hearts | `hearts.max_hearts`, `hearts.natural_loss`, `hearts.natural_base_chance`, `hearts.natural_max_chance`, `hearts.natural_min_hearts`, `hearts.guard_radius`, `hearts.guard_window_seconds`, `hearts.grace_seconds`, `hearts.inactivity_enabled`, `hearts.inactivity_days`, `hearts.price_enabled`, `hearts.price_step`, `hearts.price_cap`, `hearts.price_reset_on_acquire`, `hearts.board_enabled`, `hearts.board_interval_minutes`, `hearts.seal_enabled`, `hearts.seal_days`, `hearts.shiny_enabled`, `hearts.shiny_chance` |
| Professions | `professions.xp_cap`, `professions.progress_enabled`, `professions.progress_step`, `professions.save_seconds` |
| Server | `shop.enabled`, `balance.iron_golem_spawn_chance`, `balance.iron_golem_limit`, `balance.iron_golem_radius`, `anti_kick.minutes`, `craude.enabled`, `craude.cost`, `craude.cooldown_seconds` |

The page also links to the specialist screen that already owns its own
catalogue: **Dimensões** (`admin_dimensions`).

## Defaults, overrides and fallbacks

`GET /v1/nds-domain/config` returns two maps:

```json
{
  "settings": {
    "shop.tax_percent": "5",
    "ndscoin.welcome_amount": "100",
    "hearts.max_hearts": "3"
  },
  "overrides": {
    "shop.tax_percent": "12"
  }
}
```

- `settings` is the full catalogue resolved for inspection: an absent or
  hand-edited invalid row falls back to the catalogue default.
- `overrides` contains only rows explicitly stored in `ops.server_settings` with a
  valid value. An invalid hand-edited row is omitted so a plugin keeps its
  local fallback instead of receiving a broken value.

API-native code reads the resolved value directly: `shop.tax_percent` is the
same row the market uses for the next sale, and `ndscoin.welcome_amount` is read
by `POST /v1/players/joined` for the one-time first-join bonus (default `100`).

The Java plugins consume **overrides only**, so a server that never edited a
row in `/ndsa` keeps its existing `config.yml`, API/Postgres state or offline
SQLite fallback:

| Plugin | Poll key | Consumed keys | Local fallback |
| --- | --- | --- | --- |
| `NDSConfig` | `domain-sync-seconds` | `shop.enabled`, `balance.iron_golem_*`, `anti_kick.minutes`, `craude.*` (shared through `NdsRuntime` to the other modules) | `config.yml` (`shop-enabled`, `balance.*`, `anti-kick.minutes`, `craude.*`) |
| `NDSHearts` | `domain-sync-seconds` | `hearts.*` | `config.yml` (`pvp.*`, `death.*`, `guard.*`, `inactivity.*`, `price.*`, `seal.*`, `shiny.*`, `board.*`) |
| `NDSProfessions` | `sync-seconds` | `professions.*` | `config.yml` (`save-seconds`, `progress.*`) and API/Postgres `nds_professions_settings` (`xp_cap_level`; offline SQLite fallback) |

Plugins poll the endpoint in the background (30 s by default), apply results on
the main thread, and keep the previous snapshot if the API fails. The local
`/ndsa` reload commands trigger an immediate refresh:

- `/ndsa recarregar` for `NDSConfig`;
- `/ndsa coracoes recarregar` for `NDSHearts`;
- `/ndsa profissao recarregar` for `NDSProfessions`.

## Credentials and deployment

`NDS_DOMAIN_API_URL` and `NDS_DOMAIN_API_KEY` are the shared domain-config
credentials. Plugin-specific credentials and existing config keys remain
supported as fallbacks:

- `NDSHearts`: `NDS_DOMAIN_API_*`, then `NDS_HEARTS_API_*`, then
  `domain.api-*`, then `storage.api-*`.
- `NDSProfessions`: `NDS_PROFESSIONS_API_*`, then `NDS_DOMAIN_API_*`, then
  `api-url`/`api-key` in its `config.yml`. The same credentials persist
  profession player rows, settings and placed ability blocks through
  `/v1/nds-professions/*`; without them the plugin runs on local
  `professions.db`.
- `NDSConfig`: uses its existing `api-url`/`api-key` (same route as the rest of
  the menu) and is shared by every split module.

In the dev deployment, the `nds-minecraft` container receives
`NDS_DOMAIN_API_*` from the `nds-minecraft-api-dev` secret, and the professions
initContainer renders its `config.yml` from
`deploy/apps/dev/nds-minecraft-server/configmap-professions.yaml`, substituting
the `__API_KEY__` placeholder.

## Changing the catalogue

Editing `ops.server_settings` by hand only changes values, not the contract. To add
or change a key, follow `dev` → `main` for the API:

1. Add or update the entry in `domainconfig/settings.go` with label, bounds,
   default and material.
2. Consume the key in the API repository or in the target Java plugin (and keep
   the local fallback path).
3. Add or update the Gherkin contract in
   `modules/api/tests/features/domain.feature` and the plugin self-check.
4. Deploy the API. Existing plugins pick up the new override on their next sync.
