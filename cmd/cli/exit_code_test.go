package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestExitCodeOnUsageError(t *testing.T) {
	if args := os.Getenv("TOXIPROXY_CLI_TEST_ARGS"); args != "" {
		os.Args = append([]string{"toxiproxy-cli"}, strings.Fields(args)...)
		main()
		os.Exit(0)
	}

	testCases := []string{
		"--unknown list",
		"create --unknown redis",
		"toxic add --unknown redis",
	}

	for _, args := range testCases {
		t.Run(args, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestExitCodeOnUsageError$")
			cmd.Env = append(os.Environ(), "TOXIPROXY_CLI_TEST_ARGS="+args)
			output, err := cmd.CombinedOutput()

			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != 1 {
				t.Fatalf("expected exit code 1, got %v\n%s", err, output)
			}
		})
	}
}
