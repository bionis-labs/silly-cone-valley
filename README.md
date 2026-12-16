# Silly-Cone Valley

This is a tiny software company that lives on your Mac.

You are the boss. Everyone else is an AI.

Give the host a goal, like "add dark mode" or "write the docs for the API". They make a plan, hand the pieces to the right people, a reviewer reads every change, and when it all checks out you get one branch and one draft pull request. Nothing reaches your code until you say so.

Under the hood each person is a real coding-agent session, and you pick which one: [Claude Code](https://claude.com/claude-code), Codex or Antigravity. Everyone works in their own git worktree of your repository, so your branch stays yours while they work.

macOS for now. You need at least one of the `claude`, `codex` or `agy` command-line tools installed and signed in.

## Meet the office

The home screen is a floor plan. Every desk is a person, and you can see what they are up to: typing, waiting for a reviewer, stuck, or asking you something. You start alone with the host. The rest of the crew (fifteen characters with names you might recognise from a certain startup sitcom) is there to hire when the work needs hands. Send people home when it doesn't. It is your office.

You can also:

- **Talk to anyone.** Every person keeps one ongoing conversation with you, and they remember things.
- **Watch the work.** A task wall in your room, a monitor you can zoom into that scrolls the real diff, and a stack of pizza boxes that shows how much of your usage is gone.
- **Argue it out.** When two people get stuck on the same thing, a war room opens and they hash it out in eight short turns, or come to you.
- **Drag people to other desks.** Pick up a person, drop them somewhere else. They walk there.
- **Take a break.** Idle people wander off to the ping-pong table, the soft-serve machine or a quick game of Always Blue. On Fridays it is mostly ping-pong.
- **Get a pet.** A cat or a dog that sleeps on the desk of whoever has been working longest.
- **Look out of the window.** The sky follows your clock, and if you tell it your city, the weather too.


## Summon it

`Option+S` shows or hides the office from anywhere. There is a small icon in the menu bar too, and it shows who is busy.


## What it will not do

Surprise you. Every push and every pull request waits for your yes. Anything a person's tools want to do that your agent's own settings would ask about shows up as a card in your inbox.

It also does not pretend to be a sandbox. The people work like a normal agent session on your machine, with your files and your tools. The safety is the branch, the review and you.


## Install it

On a Mac with Homebrew:

```sh
brew install --cask bionis-labs/tap/silly-cone-valley
```

The app is not signed with an Apple developer certificate yet. The cask clears the quarantine flag so it opens normally.

## Try it without spending anything

There is a fake `claude` built in, so you can see the whole office run on a scratch repository with no login and no tokens:

```sh
./scripts/demo-m2.sh
```

Add `--real` to use your own Claude login instead.


## Build it

It is early, and it is built by one person. To build it yourself you need Go, Node 22 or newer, git, the [Wails 3](https://v3.wails.io) CLI and at least one of the agent CLIs above.

```sh
(cd frontend && npm ci)
wails3 build
./bin/scv
```

`./scripts/gate.sh` runs every check, if you want to poke around.
