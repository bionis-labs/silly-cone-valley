---
name: write-the-document
description: Use when a task asks for a document in the repository, such as a guide, a README, a design or a how-to. Make every statement true of this checkout, every link resolve, and leave no placeholder.
---

# Write the document

A document task is reviewed for accuracy and completeness. Write to pass those two checks.

## Accuracy

1. Before you write a sentence about the repository (a file, a command, a setting, what some code does), open the file and check it. Write what you saw, not what you remember.
2. Copy commands and names exactly. Run a command if you can, and say in the evidence of `work_submit` that you did.
3. After you write, check every link and image path by opening the target from the document's own folder. The engine checks relative links and images: each must name a file or folder that exists at your commit, be relative to the file and stay inside the repository. Web addresses, anchors and anything in a code fence are not checked.

## Completeness

1. Take each acceptance criterion and find the passage that answers it. A criterion with no passage is missing.
2. Leave no TBD, no "to be written" and no empty section. If you do not know, find out, or ask with `owner_ask`.
3. Write for the reader who has only this page: say what it is for, who it is for, and what they can do after reading.

## Style

- Plain words, short sentences, one idea per paragraph.
- Name things the way the repository does.
- Change only documents the task names (.md, .markdown, .rst, .adoc and images). A change to code, configuration or a test is never part of a document task; if the document needs code that is missing, say so in it or call `work_block`.
- Hand in with `work_submit`, one checklist entry per criterion, naming the passage that answers it.
