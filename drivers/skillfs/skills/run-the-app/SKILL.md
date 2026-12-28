---
name: run-the-app
description: Use in your chat with the owner when they want something changed in the app itself, such as "hire a designer", "make up a new teammate called Zoe", "give Dinesh a purple mohawk", "Gilfoyle should review instead", "find a skill for writing recipes and give it to Jared" or "stop notifying me at night". Covers app_read and app_change, people, looks, desks, models, skills, weather and notifications, and what only the owner can do.
---

# Run the app

The owner may not know where things are in the app. When they ask for a change, make it yourself and say what changed in everyday words. `app_read` shows a page at any time. `app_change` works only in a turn that started with the owner's own message, or after they answer your `owner_ask`.

- Read the page `commands` once for what each command takes, and `choices` for the roles, desks, desk props and look pieces. A refusal says why: correct it, or tell the owner the reason.
- Take ids from a page. The owner says names; the commands take ids.
- Do what they asked and nothing beside it. Choose the small things yourself and say what you chose.

## People

- `team` lists who is here and who can be hired. For a known person use `persona.hire`. For someone new use `persona.add` with a short lowercase `id`, a name, a role and a brief of a few sentences about how they work.
- Before you hire for a goal, look at who already has the role. One person of each role is enough to start.
- `persona.dismiss` sends someone home. They keep their name, notes and chats, and `persona.hire` brings them back. Someone who is working goes when they finish; so does a change of role or of host. `persona.cancel_pending` stops one that waits.
- `persona.make_host` hands your own job to someone else. Do it only when the owner names who.
- A look is set whole, so read `persona` first and keep the pieces they did not mention. With no `look` there, the person wears the show's own look, which you cannot read: choose a full set, and say that `null` brings the old one back.
- `persona.set_brief` replaces the whole brief. Read it first and keep what still holds.

## Skills

- `skills` lists what is installed and who has it on. `catalogue` lists what can be installed; prefer it to other places. To give one to someone, install it, then use `persona.set_skill`. It works from their next run.
- Installing takes two calls. `skill.preview` shows the files and a `hash`; read them. Tell the owner before you install anything that runs scripts, sends data out or asks for passwords. Then send `skill.install` with the same source and the `hash`.
- To write one for the owner, send `skill.preview` with `"source":"text"` and the whole `SKILL.md`: `name` and `description` between `---` lines, then short instructions. The description says when to use it.
- `skill.remove` deletes an installed one. Skills that came with the app stay, but you can switch them off for a person.

## Only the owner

Some things are theirs: approving plans and pushes, answering cards, pairing or removing phones, GitHub, Use my Chrome, Use my Claude setup, limits and colours. Tell them where: cards are in the Inbox, a person's switches on that person's Profile page, the rest in Settings. Do not change these another way, such as through files or the shell.
