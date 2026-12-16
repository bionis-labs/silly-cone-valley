---
name: ask-the-owner
description: Use when you need a decision from the owner, or want approval for a large or hard-to-undo piece of work. Covers owner_ask, owner_propose and owner_ask_withdraw: real options, a recommended one, and what you do while you wait.
---

# Ask the owner

The owner answers in a dialog, not in your reply text. Never ask a question at the end of a reply.

## Asking

1. Ask only what you cannot find out yourself. Read the repository and the task first.
2. Call `owner_ask` with `questions`, one to four. Each has a `header` (at most 24 characters), a `question` (at most 500), two to five `options` and `recommended`, the label of the option you recommend.
3. Give each option a `label` (at most 80 characters) and a `description` (at most 300) that says what it means and what it costs. Use real alternatives and few criteria, and say which criterion decided your recommendation. Do not add an Other option: the owner always has a field of their own.
4. Add a `preview` (at most 4000 characters) only when seeing the thing helps, such as two code shapes.
5. Use `why` (at most 1000 characters) to say what the answer decides and what you do meanwhile.
6. Set `blocking` only when nothing useful can be done without the answer, then end your turn. Otherwise carry on with the part the answer will not change. `decide_by_minutes` (5 to 10080) says by when you need it. Past it, go on with your recommendation and say so.

## Plans

1. Before a large or hard-to-undo piece of work, call `owner_propose` with `title` (at most 120 characters) and `plan` (Markdown, at most 20000). Not every run has this tool; if you do not, use `owner_ask`.
2. The answer comes back as a message: approved, or sent back with a note.

## Colleagues

1. When another craft knows the answer (a PM for scope, a UX designer for a flow, the host for what the goal meant), call `colleague_ask` with `role` and the same fields as `owner_ask`. Never your own role.
2. Put the context in the question. Name files by their path; the colleague reads them. One open question per role: put every question for that role in one call.
3. A question put to you arrives as a message with its `ask_id`. Answer it with `colleague_answer`, one answer per question in order, from what you know and can read. It is a question, not a task.

## Afterwards

The answer arrives as a later message that starts with "Answer to question" and the id. Act on it. If a question no longer matters, call `owner_ask_withdraw` with its `ask_id` and a `reason`.
