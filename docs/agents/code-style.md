# Code style and repository conventions

The codebase is a monorepo with a Go API, Java Paper plugins, SQL embedded in
the API binary, Kubernetes/Kustomize manifests and Python resource-pack
generators. Match the conventions already present in the module you touch
rather than reformatting unrelated files.

## General

- Keep changes focused; do not mix refactors, formatting churn or renames with
  a behavior change.
- Preserve existing comments that explain *why*, especially operational safety
  notes and non-obvious game mechanics.
- Prefer clear domain names over generic helpers; keep functions small enough to
  test.
- Do not add dependencies without a concrete need. Java plugin dependencies
  should use Paper's `libraries` mechanism when they must not be shaded.
- Use English for code comments, docs and commit messages. In-game literal
  strings, identifiers and config keys can remain in their original language
  (for example `profissoes`, `coracoes`, `ndsa` commands) and should be quoted
  verbatim.
- Never log credentials, API keys, tokens or full panel responses containing
  secrets.

## Go (`modules/api`)

- Follow standard `gofmt` formatting; run `gofmt` on changed files and keep
  imports grouped by standard library, third-party, then internal packages.
- Keep domain logic under `internal/domain/<domain>`, persistence beside it,
  HTTP mapping in `internal/httpapi`, and wiring in `main.go`.
- Return errors; do not panic in request paths. Wrap errors with context using
  `%w` when the caller may inspect the cause.
- Tests live in the package or in `tests/features/*.feature` for end-to-end
  behavior. Prefer table-driven tests for pure rules.
- Handlers must not log query strings or headers; keep request logging metadata
  only.

## Java (`modules/*`)

- Target the Paper API and Java release configured in the module POM (currently
  Java 25 / Paper API 26.3). Do not use newer preview features.
- Keep plugin lifecycle safe: every task, executor, listener, recipe,
  PlaceholderAPI expansion, service registration and inventory holder created
  in `onEnable` must be cleaned up in `onDisable`.
- No mutable `static` state without explicit cleanup; bridge between jars via
  reflection and JDK/Bukkit types, resolving the other plugin on each call.
- Keep game-thread work on the main thread where Bukkit requires it; move file,
  network and database IO to async tasks/executors.
- Use the shared helper/bridge APIs already present instead of duplicating HTTP
  or message formatting logic.

## SQL and YAML

- SQL in `schema.sql`/`seed.sql` must be idempotent and safe on both a fresh
  database and an existing seeded database.
- Quote and sanitize identifiers; use parameters for values.
- YAML config keys are part of the user-facing contract; renaming a key needs a
  backward-compatible fallback or a documented migration.
- Keep placeholder secrets as obvious placeholders (for example `__API_KEY__`)
  and never commit real values.

## Kubernetes and manifests

- Pin images by immutable digest (`@sha256:...`); never `:latest`.
- Keep the `nds-` naming convention, environment separation (`dev`/`prd`) and
  existing Kustomize structure.
- Do not rewrite adopted ArgoCD Applications into a generated ApplicationSet or
  change their identity; update `spec.source` in place.
- Validate rendered manifests with the repository's GitOps validation workflow
  when touching manifests.

## Python pack tooling and docs

- Keep pack generators deterministic; bump `PACK_VERSION` when Bedrock pack
  content changes.
- Documentation is Markdown/GFM and English, with relative links that resolve.
- Do not fabricate screenshots or credentials in examples; use placeholders such
  as `<player>`, `<tag>`, `api.example.com`.
