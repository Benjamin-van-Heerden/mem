package cli

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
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
			"Stop a server with `mem servers stop <pid>`",
			"2 days",
			"2 connections",
			"detached",
			"another session (pid 800)",
			"1 more server(s) from other agent sessions that are still running, left to those sessions.",
			"keep the ones the work in progress still needs and say nothing about them",
			"Tell the user about each detached server",
			"stopping it may break something",
			"Stop a server only once the user agrees, with `mem servers stop <pid>`. Never stop a process any other way.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s lacks %q:\n%s", name, want, out)
			}
		}
		if strings.Contains(out, "python3.12 -m main") || strings.Contains(out, "kill ") {
			t.Fatalf("%s names another live session's quiet server:\n%s", name, out)
		}
	}
}

func TestQuietServersOfOtherSessionsAskForNothing(t *testing.T) {
	mine, _ := sharedProject(t)
	useServers(t, runningServers[3:])
	out := onboardContext(t, mine)
	if !strings.Contains(out, "1 more server(s) from other agent sessions") || strings.Contains(out, "mem servers stop") {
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
			"A release needs no dev servers: stop vite (pid 650), bun run dev (pid 913) now, without asking, with `mem servers stop 650 913`",
			"Name the other servers under 🖥️ DEV SERVERS to the user (node portless proxy start --port 1355 (pid 700), ssh -L 35433:localhost:5432 db (pid 802))",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s lacks %q:\n%s", name, want, out)
			}
		}
	}
}

func TestServersStopReportsWhatStoppedAndFailsOnWhatDidNot(t *testing.T) {
	mine, _ := sharedProject(t)
	var asked []int
	previous := stopServers
	stopServers = func(_ context.Context, roots []string, pids []int) ([]servers.Result, error) {
		asked = pids
		if slices.Contains(pids, 4242) {
			return nil, errors.New("not a dev server of this project: 4242; nothing was stopped")
		}
		return []servers.Result{
			{Server: runningServers[0], Tree: []int{911, 912, 913}, Outcome: servers.ForceStopped},
			{Server: runningServers[1], Tree: []int{700}, Alive: []int{700}, Outcome: servers.NotStopped},
		}, nil
	}
	t.Cleanup(func() { stopServers = previous })

	if err := memErr(t, mine, "servers", "stop", "913", "4242"); err == nil || !strings.Contains(err.Error(), "4242") {
		t.Fatalf("stopping an unlisted pid: err = %v", err)
	}
	cmd := New()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"servers", "stop", "913", "700", "--dir", mine})
	err := cmd.Execute()
	if err == nil || !reflect.DeepEqual(asked, []int{913, 700}) {
		t.Fatalf("err = %v, pids = %v; want a failure for the server that still runs", err, asked)
	}
	for _, want := range []string{"✔ Stopped bun run dev (pid 913, port 3000): processes 911, 912, 913, some only by SIGKILL", "✘ Could not stop node portless proxy start --port 1355 (pid 700, port 1355): processes 700 still run."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output lacks %q:\n%s", want, out.String())
		}
	}
}
