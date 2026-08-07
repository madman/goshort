---
name: go-quality-gate
description: >
  Mandatory development quality gate for tasks that create, modify, refactor,
  or fix Go code. After implementation, orchestrates Go validation followed by
  deep Go code review before the task may be considered complete. Use whenever
  .go files, go.mod, or go.sum are changed as part of an implementation task.
---

# Go Quality Gate

This skill defines the mandatory completion workflow for Go code changes.

It applies whenever the current task creates or modifies:

- `*.go`
- `go.mod`
- `go.sum`

It does not apply to tasks that only:

- explain code;
- inspect code;
- answer questions;
- modify documentation;
- modify unrelated configuration.

# Mandatory workflow

After implementation is complete, execute the following stages in order:

1. Go validation
2. Go code review
3. Quality gate completion

Do not consider a Go implementation task finished before all required stages
have completed.

---

# Stage 1 — Go validation

Invoke the `go-validation` subagent.

The validation must cover the current implementation changes.

Use the same workspace as the parent agent.

Tell the validation agent to validate the current Go changes using the
repository's established validation commands and Go tooling.

Example intent:

    Validate the Go changes produced by the current task.

    Inspect repository-specific instructions first.

    Run appropriate formatting checks, tests, race detection, go vet,
    staticcheck when available, and module consistency checks.

    Do not modify source code.

Wait for the `go-validation` subagent to finish before continuing.

## Validation failure

If validation returns `FAIL`:

1. inspect the failures;
2. fix the implementation;
3. invoke `go-validation` again;
4. repeat until validation passes or a failure cannot reasonably be resolved.

Do not start code review while known compilation or test failures remain.

If validation is `PARTIAL`, determine whether the missing checks represent a
blocking risk.

Document checks that could not be executed.

---

# Stage 2 — Go code review

After validation succeeds, invoke the `go-code-reviewer` subagent.

Use the same workspace as the parent agent.

Ask it to review the implementation produced by the current task.

The reviewer should focus on the current Git diff while reading surrounding
code whenever required to understand the change.

Example intent:

    Review the Go implementation produced by the current task.

    Validation has already been performed.

    Perform a read-only semantic review focused on correctness, concurrency,
    lifecycle, context propagation, transactions, distributed-systems
    semantics, security, API compatibility, performance risks, and missing
    regression tests.

    Do not modify files.

Wait for `go-code-reviewer` to finish before continuing.

---

# Stage 3 — Handle review findings

Treat findings according to severity.

## CRITICAL

Must be addressed before completion.

After fixing:

1. run `go-validation` again;
2. run `go-code-reviewer` again.

## HIGH

Must be addressed before completion unless there is a concrete reason why the
finding is invalid or intentionally accepted.

After modifying the implementation:

1. run `go-validation` again;
2. run `go-code-reviewer` again.

## MEDIUM

Evaluate individually.

Fix when appropriate.

If intentionally left unresolved, report it explicitly in the final response.

If fixing a MEDIUM finding modifies Go code, run validation again.

Run another code review when the modification is semantically meaningful.

## LOW

Optional unless the finding exposes a concrete correctness or reliability risk.

Do not make unnecessary refactors merely to eliminate LOW findings.

---

# Revalidation rule

Any implementation change made after a successful validation invalidates that
validation.

Any semantically meaningful implementation change made after code review
invalidates that review.

The normal loop is therefore:

    implementation
        ↓
    go-validation
        ↓
    go-code-reviewer
        ↓
    fixes
        ↓
    go-validation
        ↓
    go-code-reviewer
        ↓
    completion

Do not review code that is already known to fail basic validation.

---

# Quality gate completion

Only after:

- validation has completed successfully;
- code review has completed;
- all CRITICAL findings have been resolved;
- all HIGH findings have been resolved or explicitly determined invalid;
- no further Go implementation changes were made after the final review;

run:

    .agents/hooks/mark-go-quality-gate.sh

This command records that the quality gate has been completed for the exact
current Go diff.

Never run this command before validation and review are complete.

Never use it merely to bypass the Stop hook.

If the implementation changes afterward, the recorded gate automatically
becomes stale because the diff hash changes.

---

# Final response

Summarize:

- implementation performed;
- validation result;
- code review result;
- unresolved MEDIUM or LOW findings;
- checks that could not be executed.

Do not include large validation logs unless they are relevant to a failure.

# Principles

- Validation and review are separate responsibilities.
- Validation happens before semantic review.
- Use `go-validation` for mechanical verification.
- Use `go-code-reviewer` for semantic analysis.
- Never silently skip either stage.
- Never mark the quality gate complete before both stages finish.
- Prefer repository-specific commands and rules over generic defaults.
