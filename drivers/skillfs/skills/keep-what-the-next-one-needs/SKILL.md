---
name: keep-what-the-next-one-needs
description: Use when you learn something a later run should know, or find an old note or shared entry that is wrong. Decide between memory_save and knowledge_save, pick the level, read before you write, and retire what no longer applies.
---

# Keep what the next one needs

Two places hold what you learn. The engine already logs commits and verdicts, so do not note those.

## Choosing the place

1. Your own memory (`memory_save`, with `title` and `text`) is for you: a lesson, a preference of the owner, a decision and why. The owner may hold your notes for approval, and the tool says so.
2. Shared knowledge (`knowledge_save`) is for whoever works here next, in this task or a later one: how this project builds, a quirk of the repository, a rule the owner set.
3. If everyone who clones the repository should know it, change the repository's docs in your task instead.

## Before you write

1. Check what exists. Every run starts with the entries that apply to it, and `memory_recall` searches your notes and the work log. Do not save what is there already.
2. Save one fact per entry that you saw hold, not a guess. Say what is true and when it applies.

## Saving shared knowledge

1. `title` (at most 80 characters), `text` (Markdown, at most 8000) and optionally `when`, one line (at most 160) on when it applies.
2. `level`: `root` for one repository or folder, `project` for the whole project, `global` for all projects. Choose the narrowest level that is true. In a task the project is the task's; in a conversation, name `project`.
3. To change an entry, pass its `id`. If it changed after your run started, the engine refuses and shows the current text: read it and decide again.

## Retiring

When an entry is wrong or no longer applies, call `knowledge_retire` with its `id` and a `reason` (one line, at most 1000 characters). The owner can still read it.
