// tests/integration/concurrent_test.go
package integration_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentLease_NoDuplicatePorts(t *testing.T) {
	dir := t.TempDir()
	n := 10 // launch 10 concurrent lease requests

	results := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(portosPath,
				"lease",
				"--app", "concurrent",
				"--service", strconv.Itoa(i),
			)
			cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
			out, err := cmd.Output()
			errs[i] = err
			results[i] = strings.TrimSpace(string(out))
		}()
	}
	wg.Wait()

	seen := make(map[string]int)
	for i, r := range results {
		if errs[i] != nil {
			t.Errorf("goroutine %d: error: %v", i, errs[i])
			continue
		}
		if _, err := strconv.Atoi(r); err != nil {
			t.Errorf("goroutine %d: expected integer port, got %q", i, r)
			continue
		}
		if prev, ok := seen[r]; ok {
			t.Errorf("duplicate port %s assigned to goroutines %d and %d", r, prev, i)
		}
		seen[r] = i
	}
}
