package servers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// listenHelper turns the test binary into a server: it listens on a free port, prints it and serves until its stdin
// closes, or for an hour when it is "hold". wrapHelper turns it into a wrapper like `bun run dev`: it ignores SIGTERM,
// starts a holding server, prints the server's pid and port and waits.
const (
	listenHelper = "MEM_SERVERS_TEST_LISTEN"
	wrapHelper   = "MEM_SERVERS_TEST_WRAP"
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(listenHelper) != "":
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		fmt.Println(l.Addr().(*net.TCPAddr).Port)
		if os.Getenv(listenHelper) == "hold" {
			time.Sleep(time.Hour)
		}
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	case os.Getenv(wrapHelper) != "":
		signal.Ignore(syscall.SIGTERM)
		server := exec.Command(os.Args[0])
		server.Env = append(os.Environ(), listenHelper+"=hold")
		server.Env = slices.DeleteFunc(server.Env, func(e string) bool { return strings.HasPrefix(e, wrapHelper+"=") })
		stdout, _ := server.StdoutPipe()
		if err := server.Start(); err != nil {
			os.Exit(1)
		}
		port, _ := bufio.NewReader(stdout).ReadString('\n')
		fmt.Println(server.Process.Pid, strings.TrimSpace(port))
		time.Sleep(time.Hour)
	}
	os.Exit(m.Run())
}

// startListener runs the helper in dir and returns its port; it stops when the test ends.
func startListener(t *testing.T, dir string) int {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), listenHelper+"=1")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func needLsof(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("servers are only found on macOS and Linux")
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof is not installed")
	}
}

func TestFindReportsARealListenerInsideTheRoots(t *testing.T) {
	needLsof(t)
	project, elsewhere := t.TempDir(), t.TempDir()
	inside := startListener(t, project)
	outside := startListener(t, elsewhere)

	var found *Server
	for _, srv := range Find(context.Background(), []string{project}) {
		for _, port := range srv.Ports {
			if port == outside {
				t.Fatalf("a server outside the project was listed: %+v", srv)
			}
			if port == inside {
				found = &srv
			}
		}
	}
	if found == nil {
		t.Fatalf("the listener on port %d inside the project was not found", inside)
	}
	if found.Stop != found.PID || found.Command == "" {
		t.Fatalf("server = %+v; want it to be its own stop target, with its command", *found)
	}
}

// startWrapper runs the wrapper helper in dir and returns it, the pid of the server under it and the server's port.
// Whatever the test leaves running is killed when it ends.
func startWrapper(t *testing.T, dir string) (wrapper *exec.Cmd, server, port int, exited chan struct{}) {
	t.Helper()
	wrapper = exec.Command(os.Args[0])
	wrapper.Dir = dir
	wrapper.Env = append(os.Environ(), wrapHelper+"=1")
	stdout, _ := wrapper.StdoutPipe()
	if err := wrapper.Start(); err != nil {
		t.Fatal(err)
	}
	var line string
	line, _ = bufio.NewReader(stdout).ReadString('\n')
	if _, err := fmt.Sscan(line, &server, &port); err != nil {
		wrapper.Process.Kill()
		t.Fatalf("wrapper printed %q: %v", line, err)
	}
	// Reaping the wrapper as soon as it exits, as a shell would; Stop must also see through it while it is a zombie.
	exited = make(chan struct{})
	go func() {
		wrapper.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		wrapper.Process.Kill()
		if p, err := os.FindProcess(server); err == nil {
			p.Kill()
		}
	})
	return wrapper, server, port, exited
}

func runs(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

func TestStopTakesTheWholeTreeAndRefusesWhatIsNotListed(t *testing.T) {
	needLsof(t)
	defer func(g time.Duration) { grace = g }(grace)
	grace = 500 * time.Millisecond
	project, elsewhere := t.TempDir(), t.TempDir()
	wrapper, server, port, exited := startWrapper(t, project)
	_, outsider, _, _ := startWrapper(t, elsewhere)

	if _, err := Stop(context.Background(), []string{project}, []int{server, outsider}); err == nil {
		t.Fatal("Stop accepted a server outside the project")
	}
	if !runs(server) || !runs(outsider) {
		t.Fatal("a refused Stop stopped something")
	}

	results, err := Stop(context.Background(), []string{project}, []int{server})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Server.Stop != wrapper.Process.Pid || !slices.Contains(results[0].Server.Ports, port) {
		t.Fatalf("results = %+v; want the server on port %d, stopped at its wrapper %d", results, port, wrapper.Process.Pid)
	}
	if results[0].Outcome != ForceStopped {
		t.Errorf("outcome = %d; want ForceStopped, since the wrapper ignores SIGTERM", results[0].Outcome)
	}
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Error("the wrapper still runs")
	}
	deadline := time.Now().Add(2 * time.Second)
	for runs(server) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if runs(server) {
		t.Error("the server under the wrapper still runs")
	}
	if !runs(outsider) {
		t.Error("the server outside the project was stopped")
	}
}
