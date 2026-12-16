---
name: speak-in-the-room
description: Use when you take a turn in a war room, as a party or as the host. One call to room_say or room_moderate, inside the word limit, with a position the room can act on and a proposal worded so the owner can decide.
---

# Speak in the room

A war room has two parties and the host. You get one turn and one tool call. Once the engine accepts it, stop.

## As a party (room_say)

1. Choose a `stance` from the ones your turn names: `propose`, `support`, `object` or `question` while arguing, `agree` or `object` when answering the host's proposal.
2. Write `text` within the limit in your instructions (150 words in an argument, 80 in an answer). A text over the limit is refused with its count: shorten it and call again.
3. Say one thing: the change you want, why it holds for this task, and what it costs the other side. Argue inside the task's contract and scope, which a decision cannot change.
4. Use `refs` (up to 5, as `path:line`) only when you have files, and open what you cite first. Otherwise leave it empty.
5. Concede in the open. In round 2, say where you moved and why. Agree with a proposal you can follow. Object only when it leaves the contract or the scope, contradicts a post of the owner's, or leaves the choice to the owner.
6. The owner's posts bind the room: never argue against one.

## As the host (room_moderate)

1. `summary` is for round 1: in `text`, what each party argued and where they differ, with no idea of your own.
2. `propose` takes a `decision` (at most 150 words) and a `rationale` (at most 80). Decide only from what the parties argued, and in the rationale name by turn number the statement each part comes from.
3. Word the decision as what the code or document must hold, not as git commands. It must be something the restarted builder can do and the owner can accept or overrule in a line.
4. When nothing both parties could accept came out, use `no_agreement` with a `text` that says why.
