package servers

import (
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type proc struct {
	ppid int
	age  time.Duration
	cpu  float64
	comm string
}

// snapshot is what lsof and ps reported, from which the project's servers are worked out.
type snapshot struct {
	// listening maps a pid to the TCP ports it listens on.
	listening map[int][]int
	procs     map[int]proc
	// dirs maps a pid to its working directory.
	dirs  map[int]string
	roots []string
	// self is mem's own pid: its ancestors are never listed, and its nearest agent is "this session".
	self int
}

var (
	agents = map[string]bool{"claude": true, "Claude": true, "codex": true, "cursor": true, "Cursor": true, "cursor-agent": true}
	// shells are where a person or an agent types commands, terminal multiplexers included: a server's tree never
	// reaches up into one, since it holds their other work.
	shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true, "csh": true, "tcsh": true, "nu": true, "pwsh": true, "xonsh": true, "elvish": true, "tmux": true, "screen": true, "zellij": true}
)

func name(comm string) string {
	return strings.TrimPrefix(path.Base(comm), "-")
}

func (s snapshot) isAgent(pid int) bool { return agents[name(s.procs[pid].comm)] }
func (s snapshot) isShell(pid int) bool { return shells[name(s.procs[pid].comm)] }

// inRoots, like the parsers below, works on slash-separated paths with package path rather than filepath: lsof and ps
// only run on Unix, and this keeps the logic the same, and its tests passing, on every OS.
func (s snapshot) inRoots(pid int) bool {
	dir, ok := s.dirs[pid]
	if !ok {
		return false
	}
	for _, root := range s.roots {
		if dir == root || strings.HasPrefix(dir, root+"/") {
			return true
		}
	}
	return false
}

// ancestry is pid followed by its ancestors, up to and including pid 1.
func ancestry(procs map[int]proc, pid int) []int {
	chain := []int{pid}
	seen := map[int]bool{pid: true}
	for {
		p, ok := procs[pid]
		if !ok || p.ppid <= 0 || seen[p.ppid] {
			return chain
		}
		pid = p.ppid
		seen[pid] = true
		chain = append(chain, pid)
	}
}

// nearestAgent is the first agent among pid's ancestors (pid itself excluded), or 0.
func (s snapshot) nearestAgent(pid int) int {
	for _, p := range ancestry(s.procs, pid)[1:] {
		if s.isAgent(p) {
			return p
		}
	}
	return 0
}

// servers lists the listening processes inside the roots, other than agents and mem's own ancestors.
func (s snapshot) servers() []Server {
	mine := map[int]bool{}
	for _, p := range ancestry(s.procs, s.self) {
		mine[p] = true
	}
	session := s.nearestAgent(s.self)
	var out []Server
	for pid, ports := range s.listening {
		p, known := s.procs[pid]
		if !known || mine[pid] || s.isAgent(pid) || !s.inRoots(pid) {
			continue
		}
		srv := Server{PID: pid, Ports: ports, Age: p.age, CPU: p.cpu, Dir: s.dirs[pid], Stop: s.stopTarget(pid)}
		switch agent := s.nearestAgent(srv.Stop); {
		case s.procs[srv.Stop].ppid == 1:
			srv.Owner = OwnerDetached
		case agent != 0 && agent == session:
			srv.Owner = OwnerThisSession
		case agent != 0:
			srv.Owner, srv.AgentPID = OwnerOtherSession, agent
		}
		out = append(out, srv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}

// stopTarget walks up from a listener while the parent works inside the roots and is neither a shell, an agent nor
// pid 1: stopping the topmost such process stops the wrapper that started the server, and the server with it. The
// name lists cannot know every shell, multiplexer and agent, so a parent is also left alone when mem itself runs
// under it, or when it has a shell or an agent among its other children: that is somebody's workspace, not a wrapper.
func (s snapshot) stopTarget(pid int) int {
	mine := map[int]bool{}
	for _, p := range ancestry(s.procs, s.self) {
		mine[p] = true
	}
	for {
		parent := s.procs[pid].ppid
		if parent <= 1 || mine[parent] || s.isShell(parent) || s.isAgent(parent) || !s.inRoots(parent) || s.hostsOthers(parent, pid) {
			return pid
		}
		pid = parent
	}
}

// hostsOthers reports whether parent has a shell or an agent among its children other than child.
func (s snapshot) hostsOthers(parent, child int) bool {
	for pid, p := range s.procs {
		if p.ppid == parent && pid != child && (s.isShell(pid) || s.isAgent(pid)) {
			return true
		}
	}
	return false
}

// parseListening reads `lsof -F pn` output for listening sockets: pid to ports.
func parseListening(out string) map[int][]int {
	ports := map[int][]int{}
	pid := 0
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && pid > 0:
			if port := portOf(line[1:]); port > 0 && !slices.Contains(ports[pid], port) {
				ports[pid] = append(ports[pid], port)
			}
		}
	}
	for pid := range ports {
		sort.Ints(ports[pid])
	}
	return ports
}

// parseDirs reads `lsof -d cwd -F pn` output: pid to working directory.
func parseDirs(out string) map[int]string {
	dirs := map[int]string{}
	pid := 0
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && pid > 0:
			dirs[pid] = path.Clean(line[1:])
		}
	}
	return dirs
}

// parseIncoming counts, per pid, the established connections whose local port is one the pid listens on. A
// server's own connections out, to a database or another server, are not use of the server.
func parseIncoming(out string, listening map[int][]int) map[int]int {
	counts := map[int]int{}
	pid := 0
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && pid > 0:
			local, _, ok := strings.Cut(line[1:], "->")
			if ok && slices.Contains(listening[pid], portOf(local)) {
				counts[pid]++
			}
		}
	}
	return counts
}

// parseProcs reads `ps -o pid=,ppid=,etime=,%cpu=,comm=` output. The command name comes last and may hold spaces.
func parseProcs(out string) map[int]proc {
	procs := map[int]proc{}
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		cpu, _ := strconv.ParseFloat(fields[3], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		procs[pid] = proc{ppid: ppid, age: parseElapsed(fields[2]), cpu: cpu, comm: strings.Join(fields[4:], " ")}
	}
	return procs
}

// parseArgs reads `ps -o pid=,args=` output: pid to its command line, shortened for display.
func parseArgs(out string) map[int]string {
	args := map[int]string{}
	for line := range strings.SplitSeq(out, "\n") {
		pid, rest, ok := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); ok && err == nil {
			args[n] = shorten(strings.TrimSpace(rest))
		}
	}
	return args
}

// shorten names executables and scripts by their base name: "/…/bin/node /…/.bin/portless proxy start" reads
// "node portless proxy start". The result is capped for a table.
func shorten(command string) string {
	fields := strings.Fields(command)
	for i, f := range fields {
		if strings.HasPrefix(f, "/") {
			fields[i] = path.Base(f)
		}
	}
	short := strings.Join(fields, " ")
	if len(short) > 80 {
		short = short[:77] + "..."
	}
	return short
}

// parseElapsed reads ps's etime, [[dd-]hh:]mm:ss.
func parseElapsed(etime string) time.Duration {
	var days int
	if d, rest, ok := strings.Cut(etime, "-"); ok {
		days, _ = strconv.Atoi(d)
		etime = rest
	}
	var total int
	for part := range strings.SplitSeq(etime, ":") {
		n, _ := strconv.Atoi(part)
		total = total*60 + n
	}
	return time.Duration(days)*24*time.Hour + time.Duration(total)*time.Second
}

// portOf reads the port from an lsof address such as "*:3001", "127.0.0.1:8000" or "[::1]:1355".
func portOf(address string) int {
	i := strings.LastIndex(address, ":")
	if i < 0 {
		return 0
	}
	port, _ := strconv.Atoi(address[i+1:])
	return port
}
