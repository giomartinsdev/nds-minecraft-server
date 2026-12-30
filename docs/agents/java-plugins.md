# Java plugin standards (`modules/*`)

The Paper plugins own execution inside the game tick. The API owns data and
rules. Read the module README and [`docs/minecraft/minecraft-hot-reload.md`](../minecraft/minecraft-hot-reload.md)
before changing plugin code.

## Modules and jars

| Module | Jar | Scope |
| --- | --- | --- |
| `modules/nds-config` | `NDSConfig.jar` | Bootstrap/infrastructure: config, HTTP client, versioned snapshots, diagnostics, shared DTO/contracts/ports, module registry |
| `modules/nds-stats` | `NDSStats.jar` | Playtime clock, statistics snapshots, ranking sweep |
| `modules/nds-pets` | `NDSPets.jar` | FreeMinecraftModels pet bridge |
| `modules/nds-notify` | `NDSNotify.jar` | Action-bar notices, announcements, notification feed |
| `modules/nds-guilds` | `NDSGuilds.jar` | Guild tag cache, PlaceholderAPI expansion, guild chat capability |
| `modules/nds-storage` | `NDSStorage.jar` | Virtual chest, selling shelf, backpack |
| `modules/nds-economy` | `NDSEconomy.jar` | Wallet sidebar, temporary deposit chest |
| `modules/nds-worldmanagement` | `NDSWorldManagement.jar` | Voice groups, screen NPCs, changelog board, anti-kick, golem control |
| `modules/nds-ai` | `NDSAI.jar` | Server-aware assistant (`/nds ai`) |
| `modules/nds-ui` | `NDSUI.jar` | `/nds` and `/ndsa` command surface, Java GUI/Bedrock forms, menu sessions, delivery, bridges |
| `modules/nds-hearts` | `NDSHearts.jar` | Heart catalog, ownership, drops, passives/actives, recipes, mirror API |
| `modules/nds-professions` | `NDSProfessions.jar` | Professions, XP/levels, HUD, abilities, API/Postgres mirror store, rankings data |
| `modules/nds-dimensions` | `NDSDimensions.jar` | Dimension ticket NPC, GUI, portal blocking, sessions (`/ndsa dimensoes`) |
| `modules/nds-chestlock` | `NDSChestsImprovements.jar` | Container locks/trust/passwords/hopper faces backed by the API (`/ndsa baus`) |

New split modules declare runtime dependencies in `plugin.yml` (`NDSUI` is the
top composite plugin; `NDSConfig` has no module dependencies). Maven dependencies
on `nds-config` and sibling modules are `provided` so shared classes are never
bundled. Provider jars keep their legacy plugin names and data folders:
`NDSHearts`, `NDSProfessions`, `NDSDimensions` and `NDSChestsImprovements`.

`modules/expansions` is reference source material only and is not built into a
production jar.

## API-first boundary

- Do not hard-code menu titles, lore, prices, slots or rules that can be rows
  in Postgres; send the click to `/v1/click` and render the response.
- The plugin must keep working when the API is briefly unavailable: show the
  configured error message, never freeze the main thread, and never cache menus
  in a way that lies after a restart.
- Fetch screens/actions asynchronously; apply inventory/player changes on the
  main thread.
- Never store an AI/panel token in a plugin or jar; secrets are injected at
  runtime through config/placeholder or environment.

## Lifecycle and reload safety

Reload via PlugManX is supported for the documented reload-safe jars
(`NDSConfig`, `NDSUI`, the split gameplay modules, `NDSHearts` and
`NDSProfessions`). For any of them:

- `onDisable` must flush state (playtime, pending chest, API mirror queue,
  legacy SQLite fallback, price/seal files), cancel owned tasks
  (`Scheduler.cancelTasks(this)`), close owned executors, close only owned
  inventories, unregister commands/listeners,
  PlaceholderAPI expansions, `ServicesManager` registrations and recipes.
- Do not rely on PAPI `persist=true` to remove itself on reload — call
  `unregister()`.
- Remove mutable statics or clear them on disable. Use shared `nds-config`
  ports/contracts for new module communication and register capabilities with
  `NdsServices`. Legacy bridges to `NDSHearts`/`NDSProfessions` stay reflection +
  JDK/Bukkit types, resolving the object on each call.
- Avoid destructive boot-only operations on reload (for example heart
  normalization); guard them with the documented JVM marker/flag and document
  restart-only config changes.
- Platform pieces (Paper, Geyser, Floodgate, ViaVersion, datapacks, worlds,
  newly installed plugins) are never hot-reloaded. Never use Paper's
  `/reload confirm`.

## Gameplay and data safety

- Player state in plugin folders, worlds, SQLite databases and YAML/JSON files
  is persistent player data; code must not delete or move it on startup/reload.
- Keep IO off the main thread; flush within the configured interval and on quit
  without blocking ticks.
- Use idempotent compensation calls for failed inventory deliveries and respect
  optimistic versions/409 conflicts for virtual chest/shelf saves.
- Preserve UUID/name handling for offline-mode and Bedrock/Floodgate players;
  do not assume Java-only skins or controls.
- Test pure rules with JUnit 5; for lifecycle-heavy changes, verify with the dev
  reload loop (`tools/ndshot/nds-hotdeploy.sh --dev ... --loop 20`) without
  running anything against production.

## Builds

Build with Java 25/Maven from the repository root; sibling modules resolve as
`provided`:

```bash
mvn -B -ntp package                         # all 14 jars
mvn -B -ntp -pl modules/nds-ui -am package  # one module + dependencies
```

Legacy provider modules (`nds-hearts`, `nds-professions`, `nds-dimensions`,
`nds-chestlock`) can also be built from their directory with `mvn -q test` and
`mvn -q package`.

Do not commit locally built jars; CI images and production releases are built
from source.
