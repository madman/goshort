#!/usr/bin/env bash
# File: .agents/hooks/go-change-hash.sh

set -euo pipefail

repo="${1:-.}"

cd "$repo"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    exit 1
fi

{
    # Unstaged tracked changes.
    git diff --no-ext-diff --binary -- \
        '*.go' \
        'go.mod' \
        'go.sum'

    # Staged changes.
    git diff --cached --no-ext-diff --binary -- \
        '*.go' \
        'go.mod' \
        'go.sum'

    # Untracked Go/module files.
    git ls-files \
        --others \
        --exclude-standard \
        -- \
        '*.go' \
        'go.mod' \
        'go.sum' |
    LC_ALL=C sort |
    while IFS= read -r file; do
        [[ -n "$file" ]] || continue

        printf 'UNTRACKED %s\n' "$file"

        if [[ -f "$file" ]]; then
            git hash-object "$file"
        fi
    done
} | git hash-object --stdin
