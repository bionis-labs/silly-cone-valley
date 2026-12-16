---
name: find-the-edge-cases
description: Use when you test or sign off on work. Probe the empty, the huge, the repeated, the out-of-order and the interrupted, write down what you tried and what happened, and report only what you saw.
---

# Find the edge cases

Normal use rarely breaks things. The edges do.

## Probe list

- Nothing: an empty input, a missing field, a blank name, zero items.
- Too much: the longest text, the biggest file, the most items.
- Odd values: a negative number, a very large one, text with accents, quotes, a leading space, a line break.
- Repeats: do it twice, press the button twice, run it again after it finished.
- Order: the steps in the wrong order, a step skipped, two things at once.
- Interruptions: stop it in the middle, lose the connection, restart it and look at what is left.
- Permissions and state: not signed in, no access, a thing that was deleted meanwhile.

## Steps

1. Pick the probes that fit the feature. Do not run all of them for a one-line change.
2. Run each probe and write down what you did and what you saw.
3. Report the failures first, each with the exact steps to repeat it.
4. List what you did not try, so nobody assumes it was covered. Put the list in the evidence of `work_submit` or in your report.
