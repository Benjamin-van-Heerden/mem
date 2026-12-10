package servers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrUnsupported is returned by Stop where Find finds nothing to stop.
var ErrUnsupported = errors.New("dev servers are only found on macOS and Linux")

// Outcome says how stopping a server ended.
type Outcome int

const (
	// Stopped means every process of the server's tree exited on SIGTERM.
	Stopped Outcome = iota
	// ForceStopped means some of them only exited on SIGKILL.
	ForceStopped
	// NotStopped means some of them are still running, such as a process owned by another user.
	NotStopped
)

// Result is what stopping one server did.
type Result struct {
	Server Server
	// Tree is the server's stop target and everything under it, the processes that were signalled.
	Tree []int
	// Alive lists the processes of Tree still running, for NotStopped.
	Alive   []int
	Outcome Outcome
}

// grace is how long a server's tree has to exit on SIGTERM before it is sent SIGKILL.
var grace = 5 * time.Second

const poll = 100 * time.Millisecond

// Stop stops the given servers of roots, each with its stop target and every process under it. Each pid must name
// a server Find would list now, by its PID or its stop target: otherwise Stop returns an error and stops nothing, so
// that a pid reused since it was listed, or one that never was a server, is never signalled.
func Stop(ctx context.Context, roots []string, pids []int) ([]Result, error) {
	if !supported() {
		return nil, ErrUnsupported
	}
	s, found := look(ctx, roots)
	targets, err := pick(found, pids)
	if err != nil {
		return nil, err
	}
	// Every tree is collected before anything is signalled: once a wrapper exits, its children move to pid 1.
	results := make([]Result, len(targets))
	for i, srv := range targets {
		results[i] = Result{Server: srv, Tree: s.tree(srv.Stop)}
		if len(results[i].Tree) == 0 {
			return nil, fmt.Errorf("pid %d cannot be stopped from here: this session runs under it; nothing was stopped", srv.Stop)
		}
	}
	for i := range results {
		results[i].Outcome, results[i].Alive = terminate(ctx, results[i].Tree)
	}
	return results, nil
}

// pick finds the listed server for each pid, once per stop target, or names the pids that are not listed.
func pick(found []Server, pids []int) ([]Server, error) {
	var targets []Server
	var unknown []string
	for _, pid := range pids {
		i := slices.IndexFunc(found, func(s Server) bool { return s.PID == pid || s.Stop == pid })
		if i < 0 {
			unknown = append(unknown, strconv.Itoa(pid))
			continue
		}
		if !slices.ContainsFunc(targets, func(s Server) bool { return s.Stop == found[i].Stop }) {
			targets = append(targets, found[i])
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("not a dev server of this project: %s; nothing was stopped", strings.Join(unknown, ", "))
	}
	return targets, nil
}

// tree is pid and its descendants. A shell under a server is part of it (`sh -c "next dev"`); agents, pid 1 and
// mem's own ancestors never are, which the stop target already ensures, and are left out all the same.
func (s snapshot) tree(pid int) []int {
	children := map[int][]int{}
	for p, info := range s.procs {
		children[info.ppid] = append(children[info.ppid], p)
	}
	mine := map[int]bool{}
	for _, p := range ancestry(s.procs, s.self) {
		mine[p] = true
	}
	var out []int
	queue := []int{pid}
	seen := map[int]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] || p <= 1 || mine[p] || s.isAgent(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
		queue = append(queue, children[p]...)
	}
	sort.Ints(out)
	return out
}

// terminate sends the tree SIGTERM, then SIGKILL to what is left after grace, and reports what still runs. Each pid
// is signalled on its own, never a process group: a server started without job control shares its group with the
// agent's shell.
func terminate(ctx context.Context, tree []int) (Outcome, []int) {
	send(tree, syscall.SIGTERM)
	alive := wait(ctx, tree, grace)
	if len(alive) == 0 {
		return Stopped, nil
	}
	send(alive, syscall.SIGKILL)
	if alive = wait(ctx, alive, time.Second); len(alive) == 0 {
		return ForceStopped, nil
	}
	return NotStopped, alive
}

func send(pids []int, sig syscall.Signal) {
	for _, pid := range pids {
		if p, err := os.FindProcess(pid); err == nil {
			p.Signal(sig)
		}
	}
}

// wait polls until none of pids runs or the time is up, and returns those still running.
func wait(ctx context.Context, pids []int, limit time.Duration) []int {
	deadline := time.Now().Add(limit)
	for {
		alive := running(ctx, pids)
		if len(alive) == 0 || time.Now().After(deadline) {
			return alive
		}
		time.Sleep(poll)
	}
}

// running lists the pids that still run. A process that has exited but not been reaped by its parent (a zombie)
// still answers signal 0, so those are checked against ps.
func running(ctx context.Context, pids []int) []int {
	var answering []int
	for _, pid := range pids {
		p, err := os.FindProcess(pid)
		if err == nil && !errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone) {
			answering = append(answering, pid)
		}
	}
	if len(answering) == 0 {
		return nil
	}
	set := map[int]bool{}
	for _, pid := range answering {
		set[pid] = true
	}
	out := run(ctx, "ps", "-o", "pid=,stat=", "-p", pidList(set))
	var alive []int
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[1], "Z") {
			continue
		}
		if pid, err := strconv.Atoi(fields[0]); err == nil && set[pid] {
			alive = append(alive, pid)
		}
	}
	sort.Ints(alive)
	return alive
}
