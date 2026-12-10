// Package servers finds the dev servers that run from a project: the user's processes that listen on a TCP port and
// work inside the project or one of its worktrees. Agents start such servers and forget them, so onboard, the log
// points and promotions list them with what the agent needs to judge whether to stop them: their age, CPU, whether
// anything is connected to them, which agent session started them, and the process to stop.
package servers

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Owner says who started a server.
type Owner int

const (
	// OwnerOther is a server started outside any agent session, such as from a terminal, whose starter still runs.
	OwnerOther Owner = iota
	// OwnerThisSession is a server started by the agent session that runs mem.
	OwnerThisSession
	// OwnerOtherSession is a server started by another agent session that is still running.
	OwnerOtherSession
	// OwnerDetached is a server whose starter has exited, leaving it to the system. Some, like a local proxy, run
	// detached on purpose, so a detached server is not necessarily abandoned: Incoming tells whether it is in use.
	OwnerDetached
)

// Server is one listening process of the project.
type Server struct {
	PID   int
	Ports []int
	// Command is the command line, with executable paths shortened to their names.
	Command string
	Age     time.Duration
	// CPU is the process's CPU use in percent, as ps reports it.
	CPU float64
	Dir string
	// Incoming counts the connections made to the server's ports: a browser, a proxy or another server using it.
	Incoming int
	Owner    Owner
	// AgentPID is the agent process that started the server, for OwnerOtherSession.
	AgentPID int
	// Stop is the process to stop: the topmost one in the project that started the server, such as `bun run dev`
	// rather than the server under it, so the whole tree goes. Never a shell or an agent.
	Stop int
}

// timeout bounds each lsof and ps call; the lists are best effort and must never hold up a command.
const timeout = 3 * time.Second

// Find lists the servers that run from roots: the repository and its worktrees. It works on macOS and Linux and
// finds nothing elsewhere, or when lsof or ps is missing or fails, so that mem says nothing it has not seen.
func Find(ctx context.Context, roots []string) []Server {
	if !supported() {
		return nil
	}
	_, found := look(ctx, roots)
	return found
}

func supported() bool { return runtime.GOOS == "darwin" || runtime.GOOS == "linux" }

// look takes the snapshot and the servers in it, with their connections and command lines.
func look(ctx context.Context, roots []string) (snapshot, []Server) {
	listening := parseListening(run(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-a", "-u", strconv.Itoa(os.Getuid()), "-F", "pn"))
	if len(listening) == 0 {
		return snapshot{}, nil
	}
	procs := parseProcs(run(ctx, "ps", "-A", "-o", "pid=,ppid=,etime=,%cpu=,comm="))
	if len(procs) == 0 {
		return snapshot{}, nil
	}
	// The working directories of the listeners and their ancestors decide which belong to the project and how far
	// up the process to stop is.
	wanted := map[int]bool{}
	for pid := range listening {
		for _, p := range ancestry(procs, pid) {
			wanted[p] = true
		}
	}
	dirs := parseDirs(run(ctx, "lsof", "-nP", "-a", "-p", pidList(wanted), "-d", "cwd", "-F", "pn"))
	s := snapshot{listening: listening, procs: procs, dirs: dirs, roots: realRoots(roots), self: os.Getpid()}
	found := s.servers()
	if len(found) == 0 {
		return s, nil
	}
	pids := map[int]bool{}
	for _, srv := range found {
		pids[srv.PID] = true
		pids[srv.Stop] = true
	}
	incoming := parseIncoming(run(ctx, "lsof", "-nP", "-a", "-p", pidList(pids), "-iTCP", "-sTCP:ESTABLISHED", "-F", "pn"), listening)
	args := parseArgs(run(ctx, "ps", "-o", "pid=,args=", "-p", pidList(pids)))
	for i := range found {
		found[i].Incoming = incoming[found[i].PID]
		if command, ok := args[found[i].Stop]; ok {
			found[i].Command = command
		} else if command, ok := args[found[i].PID]; ok {
			found[i].Command = command
		}
	}
	return s, found
}

// run returns a command's output, or "" when it cannot run. lsof exits 1 when it finds nothing.
func run(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// A locale with a decimal comma makes ps print CPU as "99,4", which does not parse.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, _ := cmd.Output()
	return string(out)
}

func pidList(pids map[int]bool) string {
	list := make([]string, 0, len(pids))
	for pid := range pids {
		list = append(list, strconv.Itoa(pid))
	}
	return strings.Join(list, ",")
}

// realRoots resolves symlinks, since lsof reports real paths (/private/var for /var on macOS).
func realRoots(roots []string) []string {
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if real, err := filepath.EvalSymlinks(root); err == nil {
			root = real
		}
		out = append(out, filepath.Clean(root))
	}
	return out
}
