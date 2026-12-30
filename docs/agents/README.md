# AI-agent standards

[`AGENTS.md`](../../AGENTS.md) is the first document every coding agent must
read. It contains the non-negotiable production safety rules and points to the
detailed standards in this folder.

| Standard | Use it when |
| --- | --- |
| [Code style](code-style.md) | Editing any Go, Java, SQL, YAML, Markdown or resource-pack file |
| [Go API](go-api.md) | Changing `modules/api` routes, domains, persistence, events or tests |
| [Java plugins](java-plugins.md) | Changing Paper plugin code, lifecycle, commands, config or hot reload |
| [SQL and schema](sql-migrations.md) | Changing `schema.sql`, `seed.sql`, queries or data shape |
| [Security and secrets](security-secrets.md) | Handling keys, credentials, panel operations, logs or public docs |
| [Docs and assets](docs-and-assets.md) | Editing README, AGENTS, `docs/**` or `docs/assets/**` |
| [Review checklist](review-checklist.md) | Before opening or approving a pull request |

## Precedence

1. Safety and operational rules in [`AGENTS.md`](../../AGENTS.md) always win.
2. A task-specific skill under [`.claude/skills/`](../../.claude/skills/) adds
   workflow detail but cannot relax the safety rules.
3. Module READMEs and runbooks explain the design of a specific component.
4. General style preferences come last.

## Core expectations

- **Change the smallest layer that solves the problem.** If the change is data
  (text, price, slot, rule, screen), use the API/database layer instead of a
  plugin rebuild. If it needs to run inside a game tick, use the owning plugin.
- **Never touch production to "check" or "fix quickly".** No restart, stop,
  jar swap or panel write without the owner's explicit order in the current
  conversation.
- **Player data is not disposable.** `/plugins/<Plugin>/`, worlds, SQLite/YAML
  databases, journals and resource packs on the game server are live state.
- **No secrets in the repository, stdout, issues or docs.** Describe sensitive
  values generically; never echo keys or tokens.
- **Verify before claiming.** Run the relevant tests/checks, inspect the actual
  code paths, and report anything you could not verify.

## Available skills

- [`nds-hot-reload`](../../.claude/skills/nds-hot-reload/SKILL.md) — deciding
  between API, config reload, plugin hot reload or a restart window.
- [`nds-api-first`](../../.claude/skills/nds-api-first/SKILL.md) — implementing
  menu/content/rule changes at the API layer with feature tests.
- [`nds-panel-ops`](../../.claude/skills/nds-panel-ops/SKILL.md) — read-only
  preparation and safe execution of live game-panel operations.
