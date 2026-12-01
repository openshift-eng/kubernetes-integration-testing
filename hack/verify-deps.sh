#!/bin/sh
set -e

# Regenerates every module's dependency files and fails if any moves.
# "go build -mod=vendor" only checks vendor/modules.txt against go.mod,
# so a vendored nested module can drift from its source unnoticed.

PATHS="go.mod go.sum */go.mod */go.sum vendor */vendor"

cd "$(dirname "$0")/.."

# shellcheck disable=SC2086
if [ -n "$(git status --porcelain -- ${PATHS})" ]; then
    echo "ERROR: uncommitted dependency changes, cannot verify. Commit or stash them first." >&2
    # shellcheck disable=SC2086
    git status --short -- ${PATHS} >&2
    exit 1
fi

make go-deps > /dev/null

# shellcheck disable=SC2086
if ! git diff --quiet -- ${PATHS}; then
    echo "ERROR: dependency files are out of date." >&2
    # shellcheck disable=SC2086
    git diff --stat -- ${PATHS} >&2
    echo "Run 'make go-deps' and commit the result." >&2
    exit 1
fi

echo "dependency files are up to date."
