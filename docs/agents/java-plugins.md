# Java plugin standards (`modules/*`)

The Paper plugins own execution inside the game tick. The API owns data and
rules. Read the module README and [`docs/minecraft/minecraft-hot-reload.md`](../minecraft/minecraft-hot-reload.md)
before changing plugin code.

## Modules and jars

| Module | Jar | Scope |
| --- | --- | --- |
| `modules/plugin` | `NascerDoSol.jar` | Commands/menus, HTTP client, Java GUI/Bedrock forms, inventory delivery, backpack/virtual chest, sidebar, bridges |
| `modules/hearts` | `NDSHearts.jar` | Heart catalog, ownership, drops, passives/actives, recipes, mirror API |
| `modules/professions` | `NDSProfessions.jar` | Professions, XP/levels, HUD, abilities, SQLite store, rankings data |
| `modules/common` | `NDSCommon.jar` | Mounts, saddles, taming items, stamina, passives, settings sync |
| `modules/dimensions` | `NDSDimensions.jar` | Dimension ticket NPC, GUI, portal blocking, sessions |
| `modules/chestsimprovements` | `NDSChestsImprovements.jar` | Container locks/trust/passwords/hopper faces backed by the API |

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

Reload via PlugManX is only supported for the documented reload-safe jars
(`NascerDoSol`, `NDSHearts`, `NDSProfessions`, `NDSCommon`). For any of them:

- `onDisable` must flush state (playtime, pending chest, SQLite DB, price/seal
  files), cancel owned tasks (`Scheduler.cancelTasks(this)`), close owned
  executors, close only owned inventories, unregister commands/listeners,
  PlaceholderAPI expansions, `ServicesManager` registrations and recipes.
- Do not rely on PAPI `persist=true` to remove itself on reload — call
  `unregister()`.
- Remove mutable statics or clear them on disable. Avoid keeping a reference to
  another plugin's class/instance; bridge via reflection and JDK/Bukkit types,
  resolving on each call.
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

Build in the changed module using Java 25/Maven:

```bash
cd modules/<module>
mvn -q test
mvn -q package
```

Do not commit locally built jars; CI images and production releases are built
from source.
