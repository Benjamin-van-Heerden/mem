---
title: Work through the remaining findings of the December review
priority: low
created_at: "2026-12-10T13:01:24+02:00"
reviewed_at: "2026-12-13T20:39:12+02:00"
---

docs/review-2026-12-10.md lists every finding of the 2026-12-10 adversarial review with its state as of that day. Nearly all were fixed between 2026-12-10 and 2026-12-13 (see the work logs of those days). What is left:

- Protection hooks still do nothing where `mem` is not on PATH (GUI Git clients), and a commit on production before its first release is not refused, since that tree has no mem config (R7).
- Self-update into a directory that cannot be written downloads the binary again at every onboard (S11).
- A pending task's status value is `todo`, which collides with the todo record (D8); renaming it needs a schema patch.
- An update to a template skill replaces its whole folder, ignored files in it included.
- The push time limits (30 seconds in sync, 60 in a promotion) are fixed, so a pre-push hook slower than that blocks every push, with a message that says so.
- Smaller, from the work records section: `Slugify` is ASCII-only (a Git user.name in Cyrillic fails with "Git user.name is not set", `José` becomes `jos`); a hand-written `created_at: 2026-01-05` on a todo is never due for review; a note or description that starts with a dash is read as a flag; two task files with the same slug cannot both be addressed.
- The Windows changes of 2026-12-13 (command lines handed to cmd as written, stopping a runnable's process tree with taskkill, the self-update rollback) compile for Windows and have a test that runs there, but ran on no Windows machine yet: the Windows workflow runs on the staging branch.
- The Improvements section of the review holds 32 ranked proposals, none started.

Decided with the user and not to be changed: mem rewrites the files it manages, so config.toml loses its comments when mem writes it, mem's hook entry is always written as mem defines it, and text typed by hand into the memories block is not kept. Record commands that leave the commit to the next commit stay as they are (decision 3 of 2026-12-10), which also settles D6.
