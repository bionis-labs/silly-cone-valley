---
name: hand-in-your-work
description: Use when you work on a task and are about to hand it in, get stuck, or need to show progress. Covers work_submit, work_block and task_progress: run the project's build and tests yourself, put the command and its result in the evidence, and say what you did not check.
---

# Hand in your work

The engine runs no command of the project. A reviewer reads your `work_submit` and cannot run anything either, so the evidence you write is the proof.

## While you work

1. Keep your checklist with `task_progress`. It takes `items`, 1 to 20 of them, each with `text` (one line, at most 120 characters) and `state` (`pending`, `doing`, `done` or `blocked`). Every call replaces the whole list, so send every item each time, with one item `doing`. Handing in marks every item that is not `blocked` as done, so take out what you skipped first.
2. Find out how this repository builds and tests: read the README, the build file, the scripts folder and the CI configuration. Run one existing test before you change anything. If there is no way to run tests, say so in your hand-in.
3. When you add behaviour and a test is cheap, write the test first and watch it fail for the right reason, then make it pass.

## Handing in

1. Commit your work in each repository root you changed. Do not push.
2. Run the build and the tests yourself.
3. Call `work_submit` once, with a `checklist` that has one entry per acceptance criterion id: `criterion` (a1, a2, ...), `met` (true only when you saw it hold) and `evidence`. Evidence is the command you ran and what it showed, or the file and line that does it. "Tests pass" is not evidence. A criterion you could not check is `met` false, with the reason.
4. Your task prompt names the task's review level, and a prompt that names no level means the full review. If you changed more than the task said, touched a test you did not write, or are unsure of a part, ask for more review: add `review` with a higher `level` (`light` or `full`) and a `reason` of one line to `work_submit`. A hand-in can only raise the level. If another craft should look at one question, such as ux on a screen you changed, add `consult` with a `role` and an `ask` of one question: that role reads the work after the review. Never your own role, the host or the reviewer, and one per role.
5. Put in the evidence what changed, in the words of the task, and what you did not check. If something failed or surprised you, say it first. Then stop.

## When you cannot go on

Call `work_block` with `reason` when a permission or a piece of information is missing and you would otherwise guess. For a decision, ask with `owner_ask` and keep working. Set `conflicts_with` to another task's key only when your contract contradicts that task's contract or delivered work.
