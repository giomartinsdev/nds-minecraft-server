# Contributing

Thanks for helping improve Nascer do Sol. This project is both open-source code
and a live-game operations repository, so contributions must respect the safety
rules in [AGENTS.md](../AGENTS.md) and keep public documentation free of private
infrastructure details.

## Before you start

1. Read [AGENTS.md](../AGENTS.md) (especially the production safety rules) and
   the [agent standards](agents/README.md) relevant to your change.
2. Check the [architecture](architecture.md), [features](features.md) and
   [development](development.md) guides to understand where a change belongs.
3. Make sure local tests can run: Go 1.25 + Docker for the API; JDK 25 + Maven
   for plugins; Python 3 for pack generators.

## Branch and release flow

- Work on the **`dev`** branch (or a feature branch targeting `dev`). Pushing to
  `dev` triggers tests and automatically publishes dev images/digests for the
  affected modules; ArgoCD deploys the dev environment.
- Open a pull request **`dev` → `main`** once validated. Merging to `main`
  builds production API images and, for plugins, publishes the release jar and
  hot-deploys it to the live game panel through PlugManX with backup,
  byte-for-byte verification and automatic rollback on reload failure.
- Never deploy or modify production outside the `dev` → `main` flow.
- Never commit directly to `main` for code changes; use the PR flow.
- Do not merge a PR with failing tests or unresolved review comments.

## What belongs where

| Change | Layer | Typical location |
| --- | --- | --- |
| Menu text, icon, slot, lore, poll/shop/guild data, rules rendered by the API | API/Postgres | `modules/api/internal/postgres/seed.sql`, domain code, feature tests |
| Gameplay execution in Paper (damage, blocks, chests, inventory, voice, HUD) | Plugin jar | `modules/nds-*` (one module per jar; see [Java plugin standards](agents/java-plugins.md)) |
| Resource-pack art / item models / datapacks | Packs | `deploy/apps/dev/nds-minecraft-server/*-pack/` |
| Documentation, guides, public assets | Docs | `README.md`, `AGENTS.md`, `docs/` |
| CI/CD, Kubernetes workloads | GitOps | `deploy/`, `.github/` (only when the task requires it) |

If a change can be described as data (number, text, list, rule), prefer the API
layer over a plugin rebuild. If it needs a game event/tick, it belongs in the
appropriate plugin jar.

## Coding and tests

- **Go API:** keep domain logic in `internal/domain/<name>`, repositories in the
  domain, HTTP mapping in `internal/httpapi`, and composition in `main.go`.
  Add Gherkin scenarios under `modules/api/tests/features/` for behavior
  changes; tests run against real Postgres via testcontainers. Run
  `cd modules/api && go test ./... -count=1`.
- **Java plugins:** keep code compatible with Paper API 26.3 and Java 25. Add
  JUnit tests for pure rules; preserve reload-safe lifecycle contracts
  (`onDisable` flushes state, cancels tasks, closes executors, unregisters PAPI
  expansions/services, removes recipes, clears static state). Run
  `mvn -q test` / `mvn -q package` in the changed module.
- **SQL/schema:** embedded `schema.sql`/`seed.sql` must stay idempotent
  (`CREATE TABLE IF NOT EXISTS`, `ON CONFLICT DO NOTHING`, `IF NOT EXISTS`) and
  preserve existing player data; never add destructive statements to boot SQL.
- **Packs:** regenerate committed outputs with the scripts; bump
  `PACK_VERSION` for Bedrock content changes; do not commit downloads or large
  third-party archives.
- **Docs:** English only under `docs/` and root docs; update relative links;
  preserve commands, table data and safety warnings when translating/updating;
  no fabricated screenshots (follow `docs/assets/screenshots/README.md`).
- **Public repository hygiene:** never add private hostnames, internal registry
  addresses, panel URLs/server IDs, public IPs, personal file paths, real player
  names/identities, secret names/values or AI keys. Describe infrastructure
  generically and keep literal secrets out of code/docs/tests.

## Commits and pull requests

- Use clear, scoped conventional-style messages, e.g. `feat(api): add ...`,
  `fix(hearts): ...`, `docs: ...`, `chore(deploy): ...`.
- Keep commits focused; do not mix unrelated refactors with behavior changes.
- PR description should include: what changed and why, tests run and results,
  docs/assets updated, and any operational impact (especially if a deploy
  requires a restart window or a server jar swap).
- Reference the affected environment/layer and note whether dev hot reload was
  used; do not include exploit details or live secrets in PRs or issues.

## Review checklist

Before requesting review, check:

- [ ] Behavior is tested at the right layer; tests pass locally.
- [ ] No secrets, private endpoints, internal registry/panel IDs or personal
      data added.
- [ ] SQL changes are idempotent and non-destructive to player data.
- [ ] Plugin lifecycle cleanup is safe for hot reload (if applicable).
- [ ] Resource-pack Bedrock versions bumped and generators rerun (if
      applicable).
- [ ] Documentation is English, links resolve, assets are real or clearly
      labeled design assets.
- [ ] Production/deploy rules in [AGENTS.md](../AGENTS.md) respected (no
      unreviewed production operations).

See [docs/agents/review-checklist.md](agents/review-checklist.md) for the full
agent/human review checklist.

## Reporting bugs and ideas

- Open an issue with a clear description, affected component, expected vs actual
  behavior, and sanitized logs/screenshots.
- For security issues, follow [security.md](security.md#reporting-security-issues)
  instead of posting exploit details publicly.
- Never include API keys, panel tokens, player data or private server addresses
  in issues or pull requests.
