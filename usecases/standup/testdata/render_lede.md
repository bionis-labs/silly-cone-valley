> Erlich: The rate limit shipped, and three things wait on you.

Previous: [[standups/2026-11-26]].

Period: 2026-11-26 09:00 +00:00 to 2026-11-27 12:00 +00:00.

Knowledge: 3 entries kept, 1 changed, 1 retired; 4 not changed in 60 days.

## Needs you

- Approve the plan: Add search to the docs (goal goal-b).
- Planning failed, plan it again: Draft the launch post (goal goal-f). The host stopped without proposing a plan.
- Push the goal: Add a rate limit to the public API (goal goal-a).
- Approve the push of the task: Tidy the README (task task-9).
- Task blocked: Wire the limiter (task task-7). The staging key is missing.
- Task frozen: Move the config (task task-8). The base moved.
- Task waiting for you: Document the limit (task task-6). It ran out of attempts.
- Approval waiting: Dinesh asks to use Bash (approval approval-1).
- Goal suggested by Erlich: Cache the session lookups (suggestion suggestion-1).

## Shipped

- Task task-5: Bump the linter. Branch scv/task-5. Compare https://github.com/acme/api/compare/main...task-5. Receipts: clean rc-5a.
- Goal goal-c: Rename the config keys. Branch scv/goal-goal-c.
  - Task task-3: Rename the keys. Receipts: clean rc-3a.
- Goal goal-a: Add a rate limit to the public API. Branch scv/goal-goal-a. Pull request https://github.com/acme/api/pull/7.
  - Task task-1: Write the limiter. Receipts: clean rc-1a, review rc-1b.
  - Task task-2: Document the limit. Receipts: clean rc-2a.

## Decided

- [[decisions/2026-11-26-fix-the-login-redirect|Plan approved: Fix the login redirect]]
- [[decisions/2026-11-26-add-a-rate-limit-to-the-public-api|Plan approved: Add a rate limit to the public API]]

## In progress

- Goal goal-d: Cache the session lookups. 1 of 3 tasks merged.
- Goal goal-e: Draft the launch post. Being planned.
- Task task-10: Log the rejected calls. Dinesh, attempt 2, active.
- Task task-11: Add the retry header. Gilfoyle, attempt 1, verifying.

## At risk

- Task task-10: Log the rejected calls. On attempt 2.
- Task task-12: Publish the docs. Checks stalled: the build check has not finished.
- Task shipped with no receipt: Update the examples (task task-4). It is part of goal goal-c.

## Usage

- Runs in this period: 6. Turns: 41.
- Tokens in this period (estimated): 182340 in, 40211 out.
- Usage limits hit since the engine last started: 1.
- The lane is paused by a usage limit. It resumes at 2026-11-27 15:00 +00:00.
