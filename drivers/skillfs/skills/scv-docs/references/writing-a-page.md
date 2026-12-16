# Writing a page

## Choose the piece by what the reader needs

| The content is | Use |
|---|---|
| Two to four options or facts side by side | `grid` of `card` |
| Counts worth seeing first | `figures`, or `page-numbers` in the head |
| The state of each thing | `chip` with `data-tone`, inside `table` or `rows` |
| A sequence of stages | `stepper` |
| What leads to what | `flow`, or `flow data-row` for up to four short steps |
| What contains what | `nest` |
| The parts of a system by layer | `figure.iso` |
| Long content with facts to keep in view | `stage` |
| What most readers skip | `details` |

A diagram earns its place when it replaces a paragraph. Otherwise write the paragraph.

## Things to know

- `data-icon` is one of: floor, inbox, goals, tasks, projects, records, knowledge, activity, skills, usage, team, footprint, settings, welcome, plus, check, alert, close, more, info.
- `data-demo` in the catalogue only shows the markup under a piece. Leave it out of your page.
- The page adds the rail and the theme buttons itself.
- Put a path or a command in `<code>`, so a label never changes its case.
- A file tree is plain text in `pre.command`.

## Writing

- Lead with the answer, then the reasons.
- Plain words, short sentences, one idea in a paragraph. Name things the way the repository does.
- Headings say what the section holds. Sentence case.
- Say what you checked and what you did not. A warning is only for something the reader cannot see or cannot undo.
- Read every claim about the repository from the file first.

## Before you hand it over

- One `h1`; heading levels do not skip.
- Every `href="#x"` has a matching `id`; every link to a file resolves from the page's folder.
- No meaning carried by colour alone: chips carry words, and a diagram's states are said in text.
- Wide content scrolls inside its own box, never the page.
