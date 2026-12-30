# Review checklist

Use this checklist for any human or AI-agent contribution before requesting
review or merging. It complements the workflow in
[contributing.md](../contributing.md).

## Safety and scope

- [ ] Change is in the right layer (API data/rules vs. plugin tick execution
      vs. pack/datapack vs. docs) and does not touch production without an
      explicit owner order in the current conversation.
- [ ] No production restart, stop, jar upload, panel command or direct SQL/file
      write was performed or proposed unguardedly.
- [ ] Player data (plugin folders, worlds, `.db`/`.json`, journals, cubes) is
      preserved; boot SQL is idempotent and non-destructive.
- [ ] No unrelated modules/manifests/workflows were modified; scope is focused.

## Code and tests

- [ ] API changes include Gherkin feature coverage against a real Postgres and
      pass `cd modules/api && go test ./... -count=1` (run twice when touching
      seed/mutation logic).
- [ ] Plugin changes compile/test on Java 25 + Paper API 26.3, keep IO off the
      main thread and clean up all lifecycle resources for reload-safe jars.
- [ ] New/changed endpoints require the API key; admin actions require the
      admin flag; refund/restore/cancel routes validate caller scope and are
      idempotent.
- [ ] No query string/header/secret logging; metrics labels use route patterns.
- [ ] Bedrock/Geyser behavior considered where screens or items changed; packs
      regenerated and `PACK_VERSION` bumped when Bedrock content changed.

## Public repository hygiene

- [ ] No secrets/keys/tokens/passwords or Kubernetes Secret values/names in
      code, docs, tests or commits.
- [ ] No internal registry hostnames, panel URLs/server IDs, public host IPs,
      personal paths/usernames/emails, private endpoints or AI gateway details.
- [ ] No real player names/UUIDs or private chat screenshots; placeholders used.
- [ ] Docs are English, technically accurate, linked with resolving relative
      paths, and clearly separate historical notes from current instructions.
- [ ] Assets are real pack textures/renders or hand-authored SVGs clearly
      labeled in `docs/assets/README.md`; no fabricated gameplay screenshots.
- [ ] `AGENTS.md` safety rules and hot-reload guidance remain intact and links
      to standards/skills are valid.

## Release and operations

- [ ] Working tree contains only intended files; no committed build jars,
      local-only backups or generated secrets.
- [ ] CI/GitOps changes follow `dev` → `main`, digest-pinned images and adopted
      ArgoCD Application identity rules (only when explicitly in scope).
- [ ] Any deploy/restart/backup requirement is documented in the PR description
      with rollback steps and a verification/backup plan.
- [ ] Final summary reports files changed, validation performed, and anything
      unverified or left as a placeholder.
