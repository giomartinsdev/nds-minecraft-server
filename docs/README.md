# Documentation

Welcome to the Nascer do Sol (NDS) documentation. Start with the [root README](../README.md)
for the project overview, then use the pages below depending on what you need.

## Project guides

| Document | What it covers |
| --- | --- |
| [Architecture](architecture.md) | Components, data flow, persistence, resource packs and deployment topology |
| [Features](features.md) | Player-facing systems and the technical pieces behind them |
| [Development](development.md) | Local toolchain, builds, tests and resource-pack tools |
| [Deployment](deployment.md) | Branches, CI/CD, GitOps, digests and production jar delivery |
| [Security](security.md) | Threat model, secrets, API authentication, audit and operational safety |
| [Contributing](contributing.md) | Workflow, review expectations, documentation rules and safety constraints |

## Minecraft operations

The [docs/minecraft/](minecraft/) folder contains detailed runbooks and design
notes for the server, plugins, backups, auditing, performance and specific
feature changes. The two most important starting points are:

- [Changing without downtime](minecraft/minecraft-hot-reload.md) — API vs. hot
  reload vs. restart;
- [Operating the panel server](minecraft/minecraft-ops-painel.md) — the
  non-negotiable data-safety rules for the live server.

## Assets

[`docs/assets/`](assets/) holds the logo, banner, menu skins, icons, pet renders
and the [screenshot capture list](assets/screenshots/README.md). Only real
captures go under `assets/screenshots/`.

## Agent standards and skills

AI coding agents should start with [`AGENTS.md`](../AGENTS.md). The detailed
standards live in [`docs/agents/`](agents/README.md), and reusable task skills
live under [`.claude/skills/`](../.claude/skills/).
