package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/servers"
)

// findServers is servers.Find; tests that do not run in parallel replace it with a fixed list.
var findServers = servers.Find

// Another live session's server is left to that session, and only named when it has run this long or works this
// hard, since its session may sit idle and never reach a log point.
const (
	busyServerAge = 24 * time.Hour
	busyServerCPU = 25.0
)

// projectServers lists the dev servers running from the project and its worktrees; a folder project has none.
func projectServers(ctx context.Context, p project.Project) []servers.Server {
	if p.Folder() {
		return nil
	}
	return findServers(ctx, git.Worktrees(ctx, p.Root))
}

// shown leaves out the quiet servers of other live sessions, which those sessions settle themselves, and counts them.
func shown(list []servers.Server) (visible []servers.Server, quiet int) {
	for _, s := range list {
		if s.Owner == servers.OwnerOtherSession && s.Age < busyServerAge && s.CPU < busyServerCPU {
			quiet++
			continue
		}
		visible = append(visible, s)
	}
	return visible, quiet
}

// writeServers prints the 🖥️ DEV SERVERS section and returns the servers it listed.
func writeServers(out io.Writer, list []servers.Server) []servers.Server {
	visible, quiet := shown(list)
	if len(list) == 0 {
		return nil
	}
	output.Section(out, "🖥️ DEV SERVERS")
	if len(visible) > 0 {
		fmt.Fprintln(out, "These processes listen on a port and run from this project or its worktrees.")
		fmt.Fprintln(out)
		rows := [][]string{{"PID", "PORTS", "RUNNING", "CPU", "IN USE", "STARTED BY", "COMMAND", "STOP"}}
		for _, s := range visible {
			rows = append(rows, []string{strconv.Itoa(s.PID), ports(s.Ports), duration(s.Age), fmt.Sprintf("%.1f%%", s.CPU), connections(s.Incoming), owner(s), s.Command, fmt.Sprintf("kill %d", s.Stop)})
		}
		table(out, rows)
	}
	if quiet > 0 {
		if len(visible) > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "%d more server(s) from other agent sessions that are still running, left to those sessions.\n", quiet)
	}
	return visible
}

// serverSteps are the instruction lines at onboard and the log points for the listed servers.
func serverSteps(visible []servers.Server) []string {
	var steps []string
	if count(visible, servers.OwnerThisSession) > 0 {
		steps = append(steps, "Servers under 🖥️ DEV SERVERS started by this session: keep the ones the work in progress still needs and say nothing about them. Ask the user whether to stop the others.")
	}
	if count(visible, servers.OwnerDetached)+count(visible, servers.OwnerOther) > 0 {
		steps = append(steps, "Tell the user about each detached server and each one started outside an agent session under 🖥️ DEV SERVERS, with how long it has run, its CPU and whether it is in use, and ask whether to stop it. A server with connections is in use, by a browser, a proxy or another server, so stopping it may break something: say so.")
	}
	if count(visible, servers.OwnerOtherSession) > 0 {
		steps = append(steps, "Servers under 🖥️ DEV SERVERS started by another agent session that is still running belong to that session: name them to the user, since they have run for a day or work hard, and stop one only if the user wants it stopped.")
	}
	if len(steps) > 0 {
		steps = append(steps, "Stop a server only once the user agrees, with the command in its STOP column. Never stop a shell, an agent or anything not listed.")
	}
	return steps
}

// promotionSteps are the instruction lines after a release. A release needs no dev servers, so the ones that are
// clearly safe to stop, this session's and detached ones nothing is connected to, are stopped without asking; the
// rest may be in use elsewhere and go to the user.
func promotionSteps(visible []servers.Server) []string {
	var safe, rest []string
	for _, s := range visible {
		name := fmt.Sprintf("%s (pid %d)", s.Command, s.PID)
		if s.Owner == servers.OwnerThisSession || (s.Owner == servers.OwnerDetached && s.Incoming == 0) {
			safe = append(safe, name)
		} else {
			rest = append(rest, name)
		}
	}
	var steps []string
	if len(safe) > 0 {
		steps = append(steps, fmt.Sprintf("A release needs no dev servers: stop %s now, without asking, with the command in each one's STOP column, and tell the user what you stopped.", strings.Join(safe, ", ")))
	}
	if len(rest) > 0 {
		steps = append(steps, fmt.Sprintf("Name the other servers under 🖥️ DEV SERVERS to the user (%s): they are in use or belong to another agent session. Stop one only if the user wants it stopped. Never stop a shell, an agent or anything not listed.", strings.Join(rest, ", ")))
	}
	return steps
}

func count(list []servers.Server, o servers.Owner) int {
	n := 0
	for _, s := range list {
		if s.Owner == o {
			n++
		}
	}
	return n
}

func owner(s servers.Server) string {
	switch s.Owner {
	case servers.OwnerThisSession:
		return "this session"
	case servers.OwnerOtherSession:
		return fmt.Sprintf("another session (pid %d)", s.AgentPID)
	case servers.OwnerDetached:
		return "detached"
	}
	return "outside an agent session"
}

func ports(list []int) string {
	text := make([]string, len(list))
	for i, p := range list {
		text[i] = strconv.Itoa(p)
	}
	return strings.Join(text, ",")
}

func connections(n int) string {
	switch n {
	case 0:
		return "no"
	case 1:
		return "1 connection"
	}
	return fmt.Sprintf("%d connections", n)
}

// duration reads a running time the way a person would: "40 min", "5 hours", "3 days".
func duration(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 2*time.Hour:
		return "1 hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return days(d)
}
