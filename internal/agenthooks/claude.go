// Package agenthooks maintains mem's hook entries in the configuration files of the coding agents it supports.
package agenthooks

import (
	"encoding/json"
	"strings"
)

// ClaudeSettingsPath is the project's shared Claude Code settings file, relative to the repository root.
const ClaudeSettingsPath = ".claude/settings.json"

// CompactCommand runs mem's catch-up after compaction; PromptCommand reports the work since the last work log
// when the user sends a message. Both do nothing where mem is not installed.
const (
	CompactCommand = "command -v mem >/dev/null 2>&1 && mem hook compact || true"
	PromptCommand  = "command -v mem >/dev/null 2>&1 && mem hook prompt || true"
)

type hookEntry struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

var (
	compactEntry = hookEntry{Matcher: "compact", Hooks: []hookCommand{{Type: "command", Command: CompactCommand, Timeout: 60}}}
	promptEntry  = hookEntry{Hooks: []hookCommand{{Type: "command", Command: PromptCommand, Timeout: 10}}}
)

// ClaudeHooks says which of mem's Claude Code hooks a project wants.
type ClaudeHooks struct {
	Compact, Prompt bool
}

// SyncClaude adds, updates or removes mem's hooks in .claude/settings.json: the SessionStart "compact" catch-up and
// the UserPromptSubmit work-log nudge. It keeps every other setting and its order, writes only when mem's entries
// change and reports whether it did.
func SyncClaude(root string, want ClaudeHooks) (bool, error) {
	return syncFile(root, ClaudeSettingsPath, "{}", claudeEntries(want))
}

func claudeEntries(want ClaudeHooks) []memEntry {
	return []memEntry{
		{"SessionStart", compactEntry, commandEntry("mem hook compact"), want.Compact},
		{"UserPromptSubmit", promptEntry, commandEntry("mem hook prompt"), want.Prompt},
	}
}

// Check reports the first agent hook file at root that mem could not add its entries to, such as a settings file
// that is not valid JSON, without changing anything. `mem init` asks before it creates branches and pushes.
func Check(root string) error {
	for _, f := range []struct {
		rel, fresh string
		entries    []memEntry
	}{
		{ClaudeSettingsPath, "{}", claudeEntries(ClaudeHooks{Compact: true, Prompt: true})},
		{CursorHooksPath, cursorFresh, cursorEntries(true)},
		{CodexHooksPath, "{}", codexEntries(CodexHooks{Compact: true, Prompt: true})},
	} {
		if _, err := render(root, f.rel, f.fresh, f.entries); err != nil {
			return err
		}
	}
	return nil
}

// commandEntry recognises mem's matcher group by a command in its nested hooks list, in Claude Code's and Codex's
// files. A group that holds other handlers too is returned without mem's, so that they are kept.
func commandEntry(marker string) func(json.RawMessage) (bool, json.RawMessage) {
	return func(raw json.RawMessage) (bool, json.RawMessage) {
		var group object
		var handlers, others []json.RawMessage
		if json.Unmarshal(raw, &group) != nil {
			return false, nil
		}
		if list, _ := group.get("hooks"); json.Unmarshal(list, &handlers) != nil {
			return false, nil
		}
		for _, raw := range handlers {
			var h hookCommand
			if json.Unmarshal(raw, &h) != nil || !strings.Contains(h.Command, marker) {
				others = append(others, raw)
			}
		}
		if len(others) == len(handlers) {
			return false, nil
		}
		if len(others) == 0 {
			return true, nil
		}
		list, err := marshal(others)
		if err != nil {
			return true, nil
		}
		group.set("hooks", list)
		rest, err := marshal(group)
		if err != nil {
			return true, nil
		}
		return true, rest
	}
}
