package cli

import (
	"fmt"
	"strings"
)

// excerpt returns the start of a Markdown body that fits limit bytes, with a description of what it leaves out: how
// many lines, and which `## ` sections they hold. It cuts at the last paragraph break outside a code fence, or at a
// line end when there is none. A body within the limit comes back whole, with an empty description.
func excerpt(body string, limit int) (shown, omitted string) {
	body = strings.TrimSpace(body)
	if len(body) <= limit {
		return body, ""
	}
	lines := strings.Split(body, "\n")
	fits, paragraph, size, fenced := 0, 0, 0, false
	for i, line := range lines {
		if size += len(line) + 1; size > limit {
			break
		}
		fits = i + 1
		if isFence(line) {
			fenced = !fenced
		}
		if !fenced && strings.TrimSpace(line) == "" {
			paragraph = i
		}
	}
	cut := paragraph
	if cut == 0 {
		cut = fits
	}
	// A heading with nothing under it would be left dangling: its section then counts as left out.
	for cut > 0 {
		if last := strings.TrimSpace(lines[cut-1]); last != "" && !strings.HasPrefix(last, "#") {
			break
		}
		cut--
	}

	section, fenced := "", false
	for _, line := range lines[:cut] {
		if isFence(line) {
			fenced = !fenced
		}
		if name, ok := sectionName(line); ok && !fenced {
			section = name
		}
	}
	var rest []string
	for _, line := range lines[cut:] {
		if isFence(line) {
			fenced = !fenced
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, heading := sectionName(line)
		heading = heading && !fenced
		switch {
		case heading:
			rest = append(rest, name)
		case len(rest) == 0 && section != "":
			rest = append(rest, "the rest of "+section)
		case len(rest) == 0:
			rest = append(rest, "the text before the first section")
		}
	}
	return strings.TrimSpace(strings.Join(lines[:cut], "\n")), fmt.Sprintf("%d more line(s): %s", len(lines)-cut, strings.Join(rest, ", "))
}

func isFence(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}

func sectionName(line string) (string, bool) {
	name, ok := strings.CutPrefix(line, "## ")
	return strings.TrimSpace(name), ok
}
