// tests/integration/main_test.go
package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var portosPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "portos-bin-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	portosPath = filepath.Join(tmp, "portos")

	// Use the full module import path so this works regardless of working directory.
	out, err := exec.Command("go", "build", "-o", portosPath, "github.com/saul-marquez/portos/cmd/portos").CombinedOutput()
	if err != nil {
		panic("build failed: " + string(out))
	}

	os.Exit(m.Run())
}
