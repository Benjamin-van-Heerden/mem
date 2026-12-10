package servers

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// The process tree below follows what lsof and ps reported on a Mac with several agent sessions open: this
// session's `bun run dev` under its job shell, another session's ssh tunnel, a detached portless proxy routing
// traffic, a server started from a terminal, a worktree's server, and processes that must never be listed.
const (
	psFixture = `    1     0 19-00:58:09   0.1 /sbin/launchd
  500     1 01:00:00   0.0 /System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal
  501   500 01:00:00   0.0 -zsh
  900   501 02:00:00   3.0 /Users/me/Library/Application Support/Claude/claude-code/2.1.334/0a42/claude.app/Contents/MacOS/claude
  901   900    00:10   0.0 /bin/zsh
  902   901    00:01   0.0 mem
  910   900    30:00   0.0 /bin/zsh
  911   910    30:00   0.1 /opt/homebrew/bin/bun
  912   911    30:00   0.0 node
  913   912    30:00  12.5 next-server (v16.2.10)
  800   500 02-21:42:48   1.4 /Users/me/Library/Application Support/Claude/claude-code/2.1.334/0a42/claude.app/Contents/MacOS/claude
  801   800 02-21:35:52   0.0 bash
  802   801 02-13:30:29   0.0 ssh
 1301   800    05:00   0.0 zsh
 1300  1301    05:00   0.0 python3.12
  700     1 02-22:30:59   0.4 /Users/me/.local/share/mise/installs/node/26.12.1/bin/node
  600   501 01:00:00   0.0 python3.12
  990     1 19-00:58:00   0.0 /opt/homebrew/opt/postgresql@18/bin/postgres`
	listenFixture = "p913\nf20\nn*:3000\nf21\nn[::1]:3000\np802\nf4\nn127.0.0.1:35433\np700\nf15\nn[::1]:1355\nf16\nn127.0.0.1:1355\np600\nf3\nn127.0.0.1:8000\np900\nf21\nn127.0.0.1:57417\np990\nf7\nn127.0.0.1:5432\np1300\nf3\nn127.0.0.1:8001\n"
	dirsFixture   = "p913\nfcwd\nn/p/web\np912\nfcwd\nn/p\np911\nfcwd\nn/p\np910\nfcwd\nn/p\np802\nfcwd\nn/p\np801\nfcwd\nn/p\np700\nfcwd\nn/p\np600\nfcwd\nn/p\np900\nfcwd\nn/p\np990\nfcwd\nn/opt/homebrew/var/postgresql@18\np1300\nfcwd\nn/wt/feature\np1301\nfcwd\nn/wt/feature\n"
	// The proxy has one connection in (from a browser) and one out (to the server it routes to); the dev server has
	// one browser connection and one to its database.
	establishedFixture = "p700\nf17\nn[::1]:1355->[::1]:50634\nf18\nn127.0.0.1:50635->127.0.0.1:4757\np913\nf22\nn[::1]:3000->[::1]:51000\nf23\nn127.0.0.1:50000->127.0.0.1:5432\n"
)

func TestServersAreAttributedToTheirSessionAndStoppedAtTheirWrapper(t *testing.T) {
	listening := parseListening(listenFixture)
	s := snapshot{listening: listening, procs: parseProcs(psFixture), dirs: parseDirs(dirsFixture), roots: []string{"/p", "/wt/feature"}, self: 902}
	got := map[int]Server{}
	for _, srv := range s.servers() {
		got[srv.PID] = srv
	}
	want := map[int]struct {
		owner Owner
		agent int
		stop  int
		ports []int
	}{
		913:  {OwnerThisSession, 0, 911, []int{3000}},
		802:  {OwnerOtherSession, 800, 802, []int{35433}},
		700:  {OwnerDetached, 0, 700, []int{1355}},
		600:  {OwnerOther, 0, 600, []int{8000}},
		1300: {OwnerOtherSession, 800, 1300, []int{8001}},
	}
	if len(got) != len(want) {
		t.Fatalf("servers = %v; want pids %v (agents, mem's ancestors and processes outside the roots excluded)", got, want)
	}
	for pid, w := range want {
		srv, ok := got[pid]
		if !ok || srv.Owner != w.owner || srv.AgentPID != w.agent || srv.Stop != w.stop || !reflect.DeepEqual(srv.Ports, w.ports) {
			t.Errorf("server %d = %+v; want owner %d, agent %d, stop %d, ports %v", pid, srv, w.owner, w.agent, w.stop, w.ports)
		}
	}
	if srv := got[913]; srv.CPU != 12.5 || srv.Age != 30*time.Minute || srv.Dir != "/p/web" {
		t.Errorf("next-server = %+v", srv)
	}

	incoming := parseIncoming(establishedFixture, listening)
	if incoming[700] != 1 || incoming[913] != 1 {
		t.Errorf("incoming = %v; want one connection in to the proxy and one to the dev server, not their connections out", incoming)
	}
}

func TestCommandsAndAgesReadLikePsPrintsThem(t *testing.T) {
	args := parseArgs("  700 /Users/me/.local/share/mise/installs/node/26.12.1/bin/node /Users/me/p/node_modules/.bin/portless proxy start --port 1355\n")
	if args[700] != "node portless proxy start --port 1355" {
		t.Errorf("command = %q", args[700])
	}
	for etime, want := range map[string]time.Duration{
		"02-22:30:59": 2*24*time.Hour + 22*time.Hour + 30*time.Minute + 59*time.Second,
		"01:00:00":    time.Hour,
		"30:00":       30 * time.Minute,
	} {
		if got := parseElapsed(etime); got != want {
			t.Errorf("parseElapsed(%q) = %v; want %v", etime, got, want)
		}
	}
}

func TestAServersTreeIsItsStopTargetAndEverythingUnderIt(t *testing.T) {
	s := snapshot{procs: parseProcs(psFixture), self: 902}
	if got := s.tree(911); !reflect.DeepEqual(got, []int{911, 912, 913}) {
		t.Errorf("tree(bun) = %v; want bun, node and next-server, not the shell above them", got)
	}
	if got := s.tree(800); got != nil {
		t.Errorf("tree(agent) = %v; want nothing: an agent is never stopped", got)
	}
	if got := s.tree(901); got != nil {
		t.Errorf("tree(mem's shell) = %v; want nothing: mem's ancestors are never stopped", got)
	}
}

func TestStoppingRefusesPidsThatAreNotListedAndStopsNothing(t *testing.T) {
	found := []Server{{PID: 913, Stop: 911}, {PID: 914, Stop: 911}, {PID: 700, Stop: 700}}
	if _, err := pick(found, []int{913, 501}); err == nil || !strings.Contains(err.Error(), "501") {
		t.Errorf("pick with an unlisted pid: err = %v; want it named", err)
	}
	got, err := pick(found, []int{911, 914, 700})
	if err != nil || len(got) != 2 || got[0].Stop != 911 || got[1].Stop != 700 {
		t.Errorf("pick = %v, %v; want one target per tree, accepting the stop pid", got, err)
	}
}

func TestAServerIsNeverStoppedAtAShellAMultiplexerOrWhatMemRunsUnder(t *testing.T) {
	// A tmux server started in the project holds a pane shell with an editor and a window running bun; a shell mem
	// has no name for runs a server next to another job; an agent mem has no name for runs mem and a server.
	procs := parseProcs(`    1     0 10:00   0.0 /sbin/launchd
  100     1 10:00   0.0 tmux
  200   100 10:00   0.0 -zsh
  210   200 10:00   0.0 nvim
  300   100 10:00   0.0 bun
  400     1 10:00   0.0 newshell
  410   400 10:00   0.0 bash
  420   400 10:00   0.0 python3
  500     1 10:00   0.0 newagent
  510   500 10:00   0.0 mem
  520   500 10:00   0.0 node`)
	dirs := map[int]string{}
	for pid := range procs {
		dirs[pid] = "/p"
	}
	s := snapshot{listening: map[int][]int{300: {3000}, 420: {8000}, 520: {5173}}, procs: procs, dirs: dirs, roots: []string{"/p"}, self: 510}
	for _, srv := range s.servers() {
		if srv.Stop != srv.PID {
			t.Errorf("server %d would be stopped at %d, with %v", srv.PID, srv.Stop, s.tree(srv.Stop))
		}
	}
	if len(s.servers()) != 3 {
		t.Fatalf("servers = %+v", s.servers())
	}
}
