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
	"github.com/spf13/cobra"
)

// findServers and stopServers are servers.Find and servers.Stop; tests that do not run in parallel replace them.
var (
	findServers = servers.Find
	stopServers = servers.Stop
)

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
		rows := [][]string{{"PID", "PORTS", "RUNNING", "CPU", "IN USE", "STARTED BY", "COMMAND"}}
		for _, s := range visible {
			rows = append(rows, []string{strconv.Itoa(s.PID), ports(s.Ports), duration(s.Age), fmt.Sprintf("%.1f%%", s.CPU), connections(s.Incoming), owner(s), s.Command})
		}
		table(out, rows)
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Stop a server with `mem servers stop <pid>`: it stops the process that started it and everything under it, and confirms what stopped.")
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
		steps = append(steps, "Stop a server only once the user agrees, with `mem servers stop <pid>`. Never stop a process any other way.")
	}
	return steps
}

// promotionSteps are the instruction lines after a release. A release needs no dev servers, so the ones this
// session started are stopped without asking. Every other one goes to the user: a detached listener with nothing
// connected may still be an SSH tunnel or a local database that somebody set up on purpose.
func promotionSteps(visible []servers.Server) []string {
	var safe, pids, rest []string
	for _, s := range visible {
		name := fmt.Sprintf("%s (pid %d)", s.Command, s.PID)
		if s.Owner == servers.OwnerThisSession {
			safe = append(safe, name)
			pids = append(pids, strconv.Itoa(s.PID))
		} else {
			rest = append(rest, name)
		}
	}
	var steps []string
	if len(safe) > 0 {
		steps = append(steps, fmt.Sprintf("A release needs no dev servers: stop %s now, without asking, with `mem servers stop %s`, and tell the user what it reports stopping.", strings.Join(safe, ", "), strings.Join(pids, " ")))
	}
	if len(rest) > 0 {
		steps = append(steps, fmt.Sprintf("Name the other servers under 🖥️ DEV SERVERS to the user (%s): this session did not start them, so they may be in use or belong to another agent session. Stop one only if the user wants it stopped, with `mem servers stop <pid>`.", strings.Join(rest, ", ")))
	}
	return steps
}

func (a *app) serversCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "servers", Short: "Stop the project's dev servers"}
	cmd.AddCommand(a.serversStop())
	return cmd
}

func (a *app) serversStop() *cobra.Command {
	return &cobra.Command{
		Use:   "stop <pid>...",
		Short: "Stop dev servers listed under 🖥️ DEV SERVERS",
		Long:  "Stops each dev server named by the PID that 🖥️ DEV SERVERS lists for it, together with the process that started it, such as `bun run dev`, and every process under that one: SIGTERM first, then SIGKILL for whatever still runs 5 seconds later. mem looks the servers up again first and refuses, stopping nothing, when a pid is not one of the dev servers of the project and its worktrees right now, so a reused pid, a shell, an agent or anything else on the machine is never signalled. Works on macOS and Linux.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pids := make([]int, len(args))
			for i, arg := range args {
				pid, err := strconv.Atoi(arg)
				if err != nil || pid <= 0 {
					return fmt.Errorf("%q is not a pid", arg)
				}
				pids[i] = pid
			}
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			results, err := stopServers(cmd.Context(), git.Worktrees(cmd.Context(), p.Root), pids)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "🛑 DEV SERVERS STOPPED")
			failed := 0
			for _, r := range results {
				name := fmt.Sprintf("%s (pid %d, port %s)", r.Server.Command, r.Server.PID, ports(r.Server.Ports))
				switch r.Outcome {
				case servers.Stopped:
					fmt.Fprintf(out, "✔ Stopped %s: processes %s.\n", name, pidText(r.Tree))
				case servers.ForceStopped:
					fmt.Fprintf(out, "✔ Stopped %s: processes %s, some only by SIGKILL after ignoring SIGTERM.\n", name, pidText(r.Tree))
				default:
					failed++
					fmt.Fprintf(out, "✘ Could not stop %s: processes %s still run.\n", name, pidText(r.Alive))
				}
			}
			if failed > 0 {
				return fmt.Errorf("%d server(s) could not be stopped", failed)
			}
			return nil
		},
	}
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

func ports(list []int) string { return numbers(list, ",") }

func pidText(pids []int) string { return numbers(pids, ", ") }

func numbers(list []int, sep string) string {
	text := make([]string, len(list))
	for i, n := range list {
		text[i] = strconv.Itoa(n)
	}
	return strings.Join(text, sep)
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
