#!/usr/bin/env bash
# File: .agents/hooks/go-quality-gate-stop.sh

set -euo pipefail

input="$(cat)"

script_dir="$(
    cd "$(dirname "${BASH_SOURCE[0]}")" && pwd
)"

fully_idle="$(
    printf '%s' "$input" | jq -r '.fullyIdle // false'
)"

termination_reason="$(
    printf '%s' "$input" | jq -r '.terminationReason // empty'
)"

# Do not turn genuine runtime/system errors into quality-gate loops.
if [[ "$termination_reason" == "error" ]]; then
    printf '{"decision":"allow"}\n'
    exit 0
fi

# Background subagents or commands may still be running.
if [[ "$fully_idle" != "true" ]]; then
    jq -n '{
        decision: "continue",
        reason: "Background work is still active. Wait for the running validation, review, or other required tasks to finish before completing the task."
    }'
    exit 0
fi

workspace_count="$(
    printf '%s' "$input" | jq '.workspacePaths | length'
)"

needs_gate=false
details=""

for ((i = 0; i < workspace_count; i++)); do
    workspace="$(
        printf '%s' "$input" | jq -r ".workspacePaths[$i]"
    )"

    [[ -d "$workspace" ]] || continue

    if ! git -C "$workspace" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
        continue
    fi

    repo_root="$(
        git -C "$workspace" rev-parse --show-toplevel
    )"

    changed_files="$(
        {
            git -C "$repo_root" diff --name-only -- \
                '*.go' \
                'go.mod' \
                'go.sum'

            git -C "$repo_root" diff --cached --name-only -- \
                '*.go' \
                'go.mod' \
                'go.sum'

            git -C "$repo_root" ls-files \
                --others \
                --exclude-standard \
                -- \
                '*.go' \
                'go.mod' \
                'go.sum'
        } | LC_ALL=C sort -u
    )"

    if [[ -z "$changed_files" ]]; then
        continue
    fi

    current_hash="$(
        "$script_dir/go-change-hash.sh" "$repo_root"
    )"

    git_dir="$(
        git -C "$repo_root" rev-parse --git-dir
    )"

    if [[ "$git_dir" != /* ]]; then
        git_dir="$repo_root/$git_dir"
    fi

    state_file="$git_dir/antigravity/go-quality-gate"

    recorded_hash=""

    if [[ -f "$state_file" ]]; then
        recorded_hash="$(cat "$state_file")"
    fi

    if [[ "$recorded_hash" != "$current_hash" ]]; then
        needs_gate=true

        details="${details}
Repository: ${repo_root}
Changed Go files:
${changed_files}
"
    fi
done

if [[ "$needs_gate" != "true" ]]; then
    printf '{"decision":"allow"}\n'
    exit 0
fi

jq -n \
    --arg details "$details" \
    '{
        decision: "continue",
        reason: (
            "The current Go changes have not passed the mandatory Go quality gate.\n\n" +
            "Before finishing this task, execute the go-quality-gate workflow:\n" +
            "1. Invoke the `go-validation` subagent and wait for it to finish.\n" +
            "2. Fix validation failures and rerun validation until acceptable.\n" +
            "3. Invoke the `go-code-reviewer` subagent and wait for it to finish.\n" +
            "4. Resolve CRITICAL and HIGH findings.\n" +
            "5. After every code fix, rerun validation and repeat review when required.\n" +
            "6. Only after the final validation and review succeed, run `.agents/hooks/mark-go-quality-gate.sh`.\n\n" +
            "Do not run the marker command merely to bypass this gate.\n\n" +
            $details
        )
    }'
