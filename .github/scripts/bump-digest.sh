#!/usr/bin/env bash
# bump-digest.sh — records the digest that CI just published in git.
#
# ## Why this exists
#
# Every manifest in `deploy/apps/` pins a **digest**, not a tag:
#
#     image: registry.giomartins.dev:5000/domain-api@sha256:f5952031...
#
# Pinning a digest is the right choice (immutable, and it prevents an accidental
# "version upgrade" in the middle of another change). But that left a gap that
# had been open since the migration: CI published `:latest` to the registry and
# called the Dockhand webhook, which only touches **Docker**. No step wrote the
# new digest into the manifest — so the pod stayed on the old image, forever,
# with CI green.
#
# Measured on 2026-10-24, before the fix: `tela-api` ran
# `@sha256:91f313c4...` while `:latest` in the registry was
# `@sha256:52326c1d...`. The drift had already happened.
#
# This script closes the gap: CI publishes, resolves the digest, rewrites the
# manifest line and commits. ArgoCD (auto-sync + selfHeal) applies it.
# No Dockhand, no `compose up`, no Docker.
#
# ## Usage
#
#   ./bump-digest.sh <app> <digest>
#
# E.g.: ./bump-digest.sh domain-api sha256:52326c1d3002...
#
# Exits 0 when there is nothing to do (the digest is already in the manifest) —
# the workflow must not fail because of that.
set -euo pipefail

: "${1:?usage: bump-digest.sh <app> <digest>}"
APP="$1"
DIGEST="$2"

case "$DIGEST" in
  sha256:*) ;;
  *) echo "invalid digest: $DIGEST" >&2; exit 2 ;;
esac

REGISTRY_HOST="registry.giomartins.dev:5000"

# An app can appear in more than one manifest (today: none — but `domain-api`
# is mentioned in a comment in the registry manifest, so the filter requires
# `image:` at the start of the line). Without this filter, a comment would match
# and the script would rewrite text.
#
# `while read` instead of `mapfile`: macOS bash 3.2 (the script runs on the
# runner AND locally) has no `mapfile`.
#
# The filter accepts `@sha256:` AND `:tag`. A tag exists only on the FIRST
# deploy of an app: the manifest is born with `:latest` because the digest has
# not been published yet, and this script swaps it for `@sha256:` on the first
# CI run. After that, the line never goes back to having a tag.
FILES=$(grep -rlE "^[[:space:]]*image: ${REGISTRY_HOST}/${APP}(@sha256:|:)" deploy/apps --include='*.yaml' 2>/dev/null || true)

if [ -z "$FILES" ]; then
  echo "::error::no manifest references ${REGISTRY_HOST}/${APP}@sha256:..."
  echo "If the app is new, create the manifest before enabling the bump."
  exit 1
fi

CHANGED=0
# `IFS` with a newline: repo filenames have no spaces, and this avoids
# depending on arrays (macOS bash 3.2 has no `mapfile`).
OLDIFS="$IFS"; IFS='
'
for f in $FILES; do
  IFS="$OLDIFS"
  [ -n "$f" ] || continue
  if grep -q "${REGISTRY_HOST}/${APP}@${DIGEST}\b" "$f"; then
    echo "  $f already has ${DIGEST:0:19}..."
    continue
  fi
  echo "  $f: updating to ${DIGEST:0:19}..."
  # `perl -pi` instead of `sed -i`: macOS BSD sed and GNU sed on the runner
  # have different `-i` syntaxes, and this script runs on both.
  if grep -q "${REGISTRY_HOST}/${APP}@sha256:" "$f"; then
    # Normal path: old digest -> new digest. `\@` is NOT decoration: in
    # Perl, inside a double-quoted string, `@sha256` is interpolated as an
    # ARRAY (a valid array name) and becomes an empty string — the regex stops
    # matching and the script "works" without changing anything.
    perl -pi -e "s|(${REGISTRY_HOST}/${APP})\@sha256:[0-9a-f]{64}|\$1\@${DIGEST}|g" "$f"
  else
    # First deploy: the line still has `:tag`. Swap the tag for the digest.
    perl -pi -e "s|(${REGISTRY_HOST}/${APP}):[A-Za-z0-9._-]+|\$1\@${DIGEST}|g" "$f"
  fi
  CHANGED=1
  IFS='
'
done
IFS="$OLDIFS"

if [ "$CHANGED" -eq 0 ]; then
  echo "nothing to do (the digest is already in the manifest)"
  exit 0
fi

# Only STAGES (`git add`); the workflow commits, once per run. A matrix with
# 3 apps must not generate 3 commits (and 3 concurrent pushes to `main`).
# `$FILES` is a newline-separated list — word splitting is what we want here
# (and shellcheck warns about it).
# shellcheck disable=SC2086
git add $FILES
echo "staged"
