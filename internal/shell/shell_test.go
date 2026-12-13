package shell

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

const echoEnv = "MEM_SHELL_TEST_ECHO"

// TestMain lets the test binary stand in for a program that prints its last argument.
func TestMain(m *testing.M) {
	if os.Getenv(echoEnv) != "" {
		fmt.Printf("[%s]", os.Args[len(os.Args)-1])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAQuotedArgumentReachesTheProgramWithoutItsQuotes(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(self, ` "`) {
		t.Skip("the test binary's path needs quoting of its own:", self)
	}
	cmd := Command(context.Background(), self+` -run "A|B"`)
	cmd.Env = append(os.Environ(), echoEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "[A|B]" {
		t.Fatalf("the program received %s, %v; want [A|B]", out, err)
	}
}
