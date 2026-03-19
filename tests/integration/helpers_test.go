// tests/integration/helpers_test.go
package integration_test

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// run executes portos with its own isolated state dir and returns stdout, stderr, exit code.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command(portosPath, args...)
	cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	return strings.TrimSpace(out.String()), strings.TrimSpace(errOut.String()), code
}

// runDir is like run but uses a shared dir across calls (for testing stateful sequences).
func runDir(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(portosPath, args...)
	cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	return strings.TrimSpace(out.String()), strings.TrimSpace(errOut.String()), code
}
