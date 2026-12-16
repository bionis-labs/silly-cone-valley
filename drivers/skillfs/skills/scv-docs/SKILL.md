---
name: scv-docs
description: Use when someone asks for documentation, a design note, a spec, a report, a guide or an explainer as a page, or to restyle one. Builds a self-contained HTML page in the app's own look and the owner's colours.
---

# SCV documents

A page in the app's own look, for a person to read. You write only its sections. A Markdown file in a repository stays Markdown.

## The owner's colours

The build script takes them from the app by itself: the pair the owner picked under Settings, Appearance, or Blue when they picked none. Do not ask for them.

## Build a page

1. Read `references/writing-a-page.md` and `references/catalogue.body.html` in this skill's folder. The catalogue holds the markup of every piece, and only its classes are styled.
2. Write a body file, next to where the page will go, with `<section>` elements only: no `html`, `head`, `body`, `main`, `style` or `script`.
3. Start with a `page-head`: the title in an `h1`, one sentence saying what the page is for, up to three numbers.
4. Give each section an `id`, a `data-label` of one or two words and a `data-icon`. These become the rail.
5. Build, then hand over the one file it writes. It makes no outside requests.

```bash
sh <this skill's folder>/scripts/build.sh body.html page.html "Page title"
```

Only when the person asks for other colours, add two hex values after the title: `"#primary" "#accent"`.

6. If a browser is available, look at the page at 390 px and at full width, light and dark.

## Diagrams and interactive pages

The catalogue has the pieces for a plain figure. For anything richer, use the skills built for it when you have them:

- `diagram-design` draws an architecture, flow, sequence, state, timeline or other diagram as clean SVG. Put the result in a section of the page.
- `archify` makes an explorable diagram, with themes and export, as a page of its own. Share it with the owner as its own file, and link it from the page.

If you do not have them, say so in your hand-in and use the catalogue's figures.
