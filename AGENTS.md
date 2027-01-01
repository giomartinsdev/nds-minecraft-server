# AGENTS.md — rules for agents in this repository

Read this before touching a real server. The safety rules below are mandatory;
the detailed standards live in [`docs/agents/`](docs/agents/README.md) and the
task skills in [`.claude/skills/`](.claude/skills/).

## Production safety rules

1. **The production game server never restarts without an explicit order from
   the owner in the current conversation.** Not "quick restart", not "bring it
   back to check". If a step fails, the server stays down and you report it.
2. **`/plugins/<Plugin>/`, worlds and `.db`/`.json` files are player data.** Do
   not delete, move, or "clean up" them assuming they are leftovers. Only jars
   may be replaced, and only after keeping a copy of the previous one.
3. **A jar is replaced only with the server offline, and started only after
   downloading it back and comparing `sha256`.** The exception is the documented
   hot-reload flow (`tools/ndshot/nds-hotdeploy.sh`): server online, backup of
   the previous jar, jar verified by sha256/cmp inside the server,
   `/plugman reload`, and automatic rollback. Outside that flow, a jar still
   requires an offline server.
4. **`files/write` receives raw bytes** (`--data-binary`,
   `application/octet-stream`); JSON in the body writes JSON into the file.
   Always download the file back and compare with `cmp`.
5. **A backup only counts with `is_successful: true`** and started before the
   incident.
6. **Secrets never go to stdout** — read from a file, compare by hash.
7. **Do not commit or push without a request. Every change always flows
   through `dev` before production:** land, test and validate it on `dev`
   first, then promote `dev` → `main` through a PR/merge. Never commit directly
   to `main`, never skip `dev`, and never deploy the API or plugins outside the
   `dev` → `main` flow — not even for an urgent production fix.
8. **Environments:** `dev` branch = development namespace `dev`; `main` branch =
   production namespace `prd`. Production Applications target `main`; dev
   Applications target `dev`. Managed resource names use the `nds-` prefix.
9. **Deploy only by digest** in the GitOps manifests; never use `:latest` in a
   Deployment. The cluster CI records digests on the environment branch.
10. **Adopted Applications keep their names and UIDs.** Never delete and
    recreate an ArgoCD Application that owns the world PVC or backup CronJob;
    update `spec.source` in place with `kubectl apply`.

Full runbook, upload/download flows and the 2026-12-10 post-incident notes:
[`docs/minecraft/minecraft-ops-painel.md`](docs/minecraft/minecraft-ops-painel.md).
Security and public-repository hygiene:
[`docs/security.md`](docs/security.md) and
[`docs/agents/security-secrets.md`](docs/agents/security-secrets.md).

## Changing without downtime (read before touching plugins/menus)

NDS is API-first: menu, screens, texts and rules deploy through the API with no
restart. The reload-safe module jars (`NDSConfig`, `NDSUI`, the gameplay
modules and `NDSHearts`/`NDSProfessions`) enter via hot reload (`/plugman reload`,
~1 s, no kick) through `tools/ndshot/nds-hotdeploy.sh`. `NDSDimensions`,
`NDSChestsImprovements`, newly installed plugins, Paper, Geyser, Floodgate,
ViaVersion, datapacks and worlds require a restart window.

- Runbook: [`docs/minecraft/minecraft-hot-reload.md`](docs/minecraft/minecraft-hot-reload.md)
- Agent skill: [`.claude/skills/nds-hot-reload/SKILL.md`](.claude/skills/nds-hot-reload/SKILL.md)
- Tool: `tools/ndshot/nds-hotdeploy.sh` (`--dev`, `--panel`, `--loop N`)

Never use Paper's `/reload confirm`.

## AI-agent standards and skills

Start with [`docs/agents/README.md`](docs/agents/README.md). The standards cover
code style, the Go API, Java plugins, SQL/schema, security/secrets, docs/assets
and the review checklist. Reusable workflows are in `.claude/skills/`:

- [`nds-hot-reload`](.claude/skills/nds-hot-reload/SKILL.md) — choose API, config
  reload, plugin hot reload or a restart window;
- [`nds-api-first`](.claude/skills/nds-api-first/SKILL.md) — change menus/rules
  at the API layer with feature tests;
- [`nds-panel-ops`](.claude/skills/nds-panel-ops/SKILL.md) — safe live-panel
  file/jar/backup operations.

Contributor workflow and review expectations:
[`docs/contributing.md`](docs/contributing.md) and
[`docs/agents/review-checklist.md`](docs/agents/review-checklist.md).

## General expectations

- Verify claims against the code and tests; report anything unverified.
- Keep the public repository free of private hostnames, registry addresses,
  panel URLs/server IDs, public IPs, personal paths/usernames, real player
  data, secret names/values and API/AI keys. Use placeholders in examples.
- Do not fabricate gameplay screenshots or commit build outputs/secrets.
