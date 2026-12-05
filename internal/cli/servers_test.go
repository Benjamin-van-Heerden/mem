package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/servers"
)

// useServers makes mem see list as the project's running dev servers. Tests that call it must not run in parallel.
func useServers(t *testing.T, list []servers.Server) {
	t.Helper()
	previous := findServers
	findServers = func(context.Context, []string) []servers.Server { return list }
	t.Cleanup(func() { findServers = previous })
}

var runningServers = []servers.Server{
	{PID: 913, Ports: []int{3000}, Command: "bun run dev", Age: 40 * time.Minute, CPU: 12.5, Incoming: 1, Owner: servers.OwnerThisSession, Stop: 911},
	{PID: 700, Ports: []int{1355}, Command: "node portless proxy start --port 1355", Age: 70 * time.Hour, CPU: 0.4, Incoming: 2, Owner: servers.OwnerDetached, Stop: 700},
	{PID: 802, Ports: []int{35433}, Command: "ssh -L 35433:localhost:5432 db", Age: 50 * time.Hour, Owner: servers.OwnerOtherSession, AgentPID: 800, Stop: 802},
	{PID: 1300, Ports: []int{8001}, Command: "python3.12 -m main", Age: 5 * time.Minute, Owner: servers.OwnerOtherSession, AgentPID: 800, Stop: 1300},
}

func TestOnboardAndLogPointsListTheProjectsDevServers(t *testing.T) {
	mine, _ := sharedProject(t)
	useServers(t, runningServers)

	for name, out := range map[string]string{"onboard": onboardContext(t, mine), "log new": mem(t, mine, "log", "new")} {
		for _, want := range []string{
			"🖥️ DEV SERVERS",
			"913   3000",
			"bun run dev",
			"kill 911",
			"2 days",
			"2 connections",
			"detached",
			"another session (pid 800)",
			"1 more server(s) from other agent sessions that are still running, left to those sessions.",
			"keep the ones the work in progress still needs and say nothing about them",
			"Tell the user about each detached server",
			"stopping it may break something",
			"Stop a server only once the user agrees, with the command in its STOP column.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s lacks %q:\n%s", name, want, out)
			}
		}
		if strings.Contains(out, "python3.12 -m main") {
			t.Fatalf("%s names another live session's quiet server:\n%s", name, out)
		}
	}
}

func TestQuietServersOfOtherSessionsAskForNothing(t *testing.T) {
	mine, _ := sharedProject(t)
	useServers(t, runningServers[3:])
	out := onboardContext(t, mine)
	if !strings.Contains(out, "1 more server(s) from other agent sessions") || strings.Contains(out, "STOP column") {
		t.Fatalf("onboard with only another session's fresh server:\n%s", out)
	}

	useServers(t, nil)
	if out := onboardContext(t, mine); strings.Contains(out, "DEV SERVERS") {
		t.Fatalf("onboard lists dev servers when none run:\n%s", out)
	}
}

func TestFolderProjectsNeverLookForServers(t *testing.T) {
	blockGit(t)
	root := t.TempDir()
	mem(t, root, "init", "--folder", "--name", "work", "--description", "Our documents")
	previous := findServers
	findServers = func(context.Context, []string) []servers.Server {
		t.Error("a folder project looked for dev servers")
		return nil
	}
	t.Cleanup(func() { findServers = previous })
	mem(t, root, "onboard", "--offline")
	mem(t, root, "log", "new")
}

func TestReleasesStopTheServersThatAreClearlySafeToStop(t *testing.T) {
	mine, _ := sharedProject(t)
	idle := servers.Server{PID: 650, Ports: []int{4000}, Command: "vite", Age: 30 * time.Hour, Owner: servers.OwnerDetached, Stop: 650}
	useServers(t, append([]servers.Server{idle}, runningServers...))
	commit(t, mine, "feature.txt")

	for name, out := range map[string]string{"promote staging": mem(t, mine, "promote", "staging"), "deploy": mem(t, mine, "deploy")} {
		for _, want := range []string{
			"🖥️ DEV SERVERS",
			"A release needs no dev servers: stop vite (pid 650), bun run dev (pid 913) now, without asking",
			"Name the other servers under 🖥️ DEV SERVERS to the user (node portless proxy start --port 1355 (pid 700), ssh -L 35433:localhost:5432 db (pid 802))",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s lacks %q:\n%s", name, want, out)
			}
		}
	}
}
