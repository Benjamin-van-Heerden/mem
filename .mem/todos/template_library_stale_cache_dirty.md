---
title: 'Template library: stale cache, dirty clone and library errors'
priority: high
created_at: "2026-12-10T13:01:24+02:00"
---

Open review findings T2 to T8 in docs/review-2026-12-10.md, all reproduced: a cache that could not be refreshed downgrades items and flips between machines, and is stale forever after a force-push to the library (fetch and reset instead of pull --ff-only; apply nothing from an unrefreshed clone); a failed template promote leaves the clone dirty and its content is synced into other projects; a TOML typo in any template or a renamed template makes onboard and sync fail outright; promoting a skill pushes gitignored files; promote --to another template is overwritten by the next sync; sync re-enables a removed runnable. Code: internal/templates, internal/cli/onboard_updates.go syncTemplates.
