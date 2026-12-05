package servers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// listenHelper turns the test binary into a server for TestFindReportsARealListenerInsideTheRoots: it listens on a
// free port, prints it and serves until its stdin closes.
const listenHelper = "MEM_SERVERS_TEST_LISTEN"

func TestMain(m *testing.M) {
	if os.Getenv(listenHelper) == "1" {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		fmt.Println(l.Addr().(*net.TCPAddr).Port)
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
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

func TestFindReportsARealListenerInsideTheRoots(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("servers are only found on macOS and Linux")
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof is not installed")
	}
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
