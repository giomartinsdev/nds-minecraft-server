# Documentation and public-asset standards

This repository is prepared for public open-source presentation. Documentation
must remain technically accurate, operationally safe and free of private
infrastructure details.

## Language and tone

- Root docs (`README.md`, `AGENTS.md`, `docs/**`) are written in English.
- In-game literal commands, config keys, placeholders and Portuguese messages
  may be quoted verbatim when needed; explain their meaning in English where it
  is not obvious.
- Preserve exact commands, file paths, table values and safety warnings when
  translating or rewriting. Do not soften operational prohibitions.
- Prefer concrete, verified statements over marketing claims. If a detail comes
  from a historical incident, mark the document as historical and make clear
  which parts still apply.

## Paths and links

- Use current repository paths: `deploy/apps/dev/...`, `deploy/apps/prd/...`,
  `modules/...`, `docs/minecraft/...`, `tools/...`.
- Never reference old cluster layouts or removed directories as if they were
  current; keep them only inside clearly marked historical context.
- Every relative Markdown link must resolve to an existing file/directory.
- Use GFM tables, fenced code blocks with a language when useful, and Mermaid
  diagrams where they clarify architecture.

## Public hygiene

Remove or genericize:

- internal registry hostnames/addresses and private service names;
- game-panel provider names, URLs, server IDs and account-specific identifiers;
- public host IPs, SSH targets, personal home/backup paths and personal
  usernames/emails;
- Kubernetes Secret names/values, API keys, panel/AI tokens and private
  endpoints;
- real player names, UUIDs or chat excerpts — use `<player>` / placeholder
  examples and explain the rule rather than exposing the person.

Describe infrastructure generically ("the game panel", "the cluster registry",
"the production API hostname", `https://api.example.com`) while preserving the
operational steps and safety rules.

## Assets

- `docs/assets/` contains two hand-authored SVGs (`logo.svg`, `banner.svg`),
  GUI/item textures copied from the repository resource packs, pet/ability
  preview renders and mount textures.
- Each asset must be documented in [`docs/assets/README.md`](../assets/README.md)
  with its source.
- **Never fake gameplay screenshots.** Real captures belong in
  `docs/assets/screenshots/` following the list in
  [`screenshots/README.md`](../assets/screenshots/README.md). Design renders and
  pack textures are clearly labeled as such.
- Keep pixel art at native resolution and prefer small optimized files.

## Agent-facing docs

Keep [`AGENTS.md`](../../AGENTS.md) concise and authoritative: safety rules first,
then links to the detailed standards in [`docs/agents/`](README.md) and skills in
`.claude/skills/`. When adding a rule, update the relevant standard/runbook
rather than duplicating long text in multiple places.
