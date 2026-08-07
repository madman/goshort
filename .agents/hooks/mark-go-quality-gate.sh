# --------------------------------------------------------------------

# File: .agents/hooks/mark-go-quality-gate.sh

# --------------------------------------------------------------------

#!/usr/bin/env bash

set -euo pipefail

script_dir="$(
cd "$(dirname "${BASH_SOURCE[0]}")" &&
pwd
)"

repo_root="$(
git rev-parse --show-toplevel 2>/dev/null
)" || {
echo "Not inside a Git repository." >&2
exit 1
}

hash="$(
"$script_dir/go-change-hash.sh" "$repo_root"
)"

git_dir="$(
git -C "$repo_root" rev-parse --git-dir
)"

if [[ "$git_dir" != /* ]]; then
git_dir="$repo_root/$git_dir"
fi

state_dir="$git_dir/antigravity"
state_file="$state_dir/go-quality-gate"

mkdir -p "$state_dir"

printf '%s\n' "$hash" > "$state_file"

echo "Go quality gate recorded for diff: $hash"
