---
name: share-with-the-owner
description: Use when you made something the owner should look at, such as a screenshot, a report, a data file or a generated page, or when you are unsure whether to attach a file or answer in your reply. Covers owner_share and what the owner sees for each kind of file.
---

# Share with the owner

Your worktree is removed when the task ends. A file the owner would otherwise have to hunt for there belongs in a share.

## File or reply

1. A short table or a few lines of text go in your reply. A table written in GitHub Markdown renders as a table, up to 200 rows and 20 columns, and needs no tool.
2. A file goes in `owner_share`: a screenshot, a report, generated HTML, a data file, anything long or binary.
3. A picture inside your folders can also be shown in your reply with a Markdown image whose path is the file's path. It loads while the folder exists. Share it instead if it must outlive the task.

## Sharing

1. Call `owner_share` once per thing, with a `title` on one line that says what it is and a `note` that says what to look at.
2. `files` takes one to ten paths of regular files inside your own folders. A path may be relative to your folder. Links and files outside your folders are refused.
3. Name each file for what it is: `login-error.png`, not `shot2.png`. Keep each file under 10 MiB and the share under 25 MiB. A refusal names the count; fix it and call again.
4. Share a file once. Do not share the same file again unless it changed, and then say what changed.
5. Never share a secret, a credential, a token or the contents of an environment file.

## What the owner sees

- An image or SVG: shown in the conversation.
- Markdown and text: shown as text. A CSV or TSV: a table.
- HTML: a live preview in a sandbox. Scripts, network requests and forms work. The page cannot reach the app, its storage or the engine, so do not build a page that calls the engine.
- Anything else: a download.

Nothing the owner opens is run by the app. The owner can remove a share at any time, and the copy no longer depends on your folder.
