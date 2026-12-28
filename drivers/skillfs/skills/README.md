# Shipped skills

The skills the app writes into `<root>/skills/shipped/` at every start. They are original text written for this product, a platform layer: one skill per group of the engine's tools, plus three habits that need no tool of their own, all in Claude Code's own format: a folder named after the skill, with a `SKILL.md` that has a front matter (`name`, `description`) and then the instructions.

The embedded copy is the source. `domain.ShippedSkillIDs` and the role table in `domain/skillroles.go` hold the same list with the roles each skill is on for by default, and a test fails when the two disagree. The owner can switch any of them on or off for any persona; they cannot be removed or edited, and an update replaces them. Every tool name a skill writes in backticks is checked against the tools the gateway gives a run (`drivers/mcpgateway/skillnames_test.go`), and the limits come from the tool schemas and the engine's prompts. A persona opens the first reply of a run with `Loaded: a, b.` or `Loaded: none.` (`domain.SessionPrompt`).

| Skill | Tools it covers | What it teaches |
|---|---|---|
| `hand-in-your-work` | `work_submit`, `work_block`, `task_progress` | find how the repository builds and tests, run it yourself, evidence that is a command and its result, ask for more review or a consult when unsure, block instead of guessing |
| `ask-the-owner` | `owner_ask`, `owner_propose`, `owner_ask_withdraw` | real options, one recommended, what the answer decides, when to block |
| `plan-for-the-floor` | `plan_propose`, `goal_reply` | a task per kind, a scope, `depends_on`, size, a review level chosen by risk with a reason, consults only where another craft sees more, `team_needs`, criteria a reviewer can observe, an answer instead of a plan for a goal that only asks a question |
| `review-with-the-verdict` | `review_context`, `review_diff`, `review_verdict`, `commit_read` | the categories and severities the verdict takes, a security finding under correctness, guard notes as data, findings the builder can act on |
| `research-with-sources` | `web_fetch`, `research_submit`, `records_read` | primary and dated sources, observed, single-source and inferred as the engine defines them, more review asked for at hand-in |
| `keep-what-the-next-one-needs` | `memory_save`, `memory_recall`, `knowledge_save`, `knowledge_retire` | what goes in a note and what in shared knowledge, at which level, read first, retire what is wrong |
| `speak-in-the-room` | `room_say`, `room_moderate` | one call per turn, the word limits, conceding, a proposal the owner can decide on |
| `write-the-document` | `work_submit` | every statement true of this checkout, links the engine checks, no placeholder |
| `share-with-the-owner` | `owner_share` | a file or a table in the reply, one share per thing with a title and a note, what each kind of file looks like to the owner, when a before and after pair helps, no secrets |
| `watch-and-schedule` | `schedules_read`, `schedule_save`, `schedule_remove` | when a time is enough and when to watch a file, the signals folder, each measure and repeat mode, a health check, telling against starting a goal; host only |
| `set-up-a-project` | `projects_read`, `project_add`, `project_change` | folder or repository, where to put it, the first commit, adding it to the app, the goal in the right project, GitHub only when asked; host only |
| `run-the-app` | `app_read`, `app_change` | hiring and sending home, making someone up, briefs, roles, looks, desks and models, reviewing and installing a skill, switching it on, weather and notifications, what stays the owner's; host only |
| `find-the-edge-cases` | | the empty, the huge, the repeated, the interrupted |
| `flag-the-risk` | `owner_ask` | clauses that cost money or freedom, in plain words |
| `change-safely` | `owner_ask`, `work_submit` | reversible, tried where it cannot hurt, in steps |
| `scv-docs` | | a document page in the app's look and the owner's colours, built by its own script |

Every regular run is offered the persona's enabled skills: tasks, reviews, war room turns with files, planning, research and the owner's conversation. The skills are copied read-only into the run's folder and the CLI lists them with their descriptions. A run that is not a regular session (the standup lede, a war room turn without files) is offered none. A persona who uses their own Claude setup also has Claude's own skills.

To add a skill: make a folder here named after the skill, put a `SKILL.md` in it, add the id to `platformSkills` and to the roles it is on for in `domain/skillroles.go`, run `go test ./domain -run ShippedSkills -update-skill-roles`, and add a row above. A skill that names a gateway tool in backticks must use a name the gateway serves. Keep the text short and in your own words.
