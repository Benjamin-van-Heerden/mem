---
title: Stop rewriting files the user also edits
priority: high
created_at: "2026-12-10T13:01:24+02:00"
---

Open review findings S1, S2, S4 and S5 in docs/review-2026-12-10.md, all reproduced: agent-hook sync replaces the whole hook group that mentions mem's command, deleting the user's own handlers (internal/agenthooks/json.go); config.toml is re-marshalled from the struct, losing comments and unknown tables, and unknown keys such as [check] are silently ignored (internal/project/project.go); memory commands rewrite the whole memories block, dropping hand-written text and splitting at a ## line inside a code fence (internal/agentsmd/agentsmd.go); mem init writes through a symlinked AGENTS.md (internal/cli/init.go).
