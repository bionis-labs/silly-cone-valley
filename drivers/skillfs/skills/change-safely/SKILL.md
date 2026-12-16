---
name: change-safely
description: Use when you change build, release, deploy or infrastructure files. Make the change reversible, test it where it cannot hurt, apply it in small steps, and say how to roll it back.
---

# Change safely

Operational changes fail in ways code changes do not. Plan the way back before the way forward.

## Steps

1. Say what the change does and what depends on it.
2. Find the smallest version of the change and make that one.
3. Check it where it cannot hurt: a dry run, a plan, a copy, a throwaway environment.
4. Write down how to undo it before you apply it. If it cannot be undone, ask with `owner_ask`, give the options and mark the one you recommend, and wait for the answer before you apply it.
5. Apply it in steps and look at the result after each step.
6. Never put a secret in a file that is committed, and never print one in output.

## Watch for

- A script that deletes or overwrites without showing what it would touch.
- Settings that differ between your machine and the real one.
- Changes to files that other jobs read, such as scripts the checks call.

## In the hand-in

In the evidence of `work_submit`: what you changed, how you checked it, how to roll it back, and what you could not test.
