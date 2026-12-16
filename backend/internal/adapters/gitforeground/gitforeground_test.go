package gitforeground

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// gc runs "git gc --auto" in a repository with more packs than
// gc.autoPackLimit allows, with the given extra options, and returns its stderr.
func gc(t *testing.T, extra []string) string {
	t.Helper()
	dir := t.TempDir()
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "HOME="+dir)
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	run("init", "-q")
	run("config", "gc.autoPackLimit", "1")
	for i := 0; i < 5; i++ {
		name := filepath.Join(dir, "f"+strconv.Itoa(i))
		if err := os.WriteFile(name, []byte(strconv.Itoa(i)), 0o600); err != nil {
			t.Fatal(err)
		}
		run("-c", "gc.auto=0", "add", name)
		run("-c", "gc.auto=0", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", strconv.Itoa(i))
		run("-c", "gc.auto=0", "repack", "-q")
	}
	return run(append(extra, "gc", "--auto")...)
}

func TestConfigKeepsAutomaticMaintenanceInTheForeground(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// Control: without the options git detaches the automatic gc, which is
	// the process left to PID 1 in issue #121.
	if out := gc(t, nil); !strings.Contains(out, "in background") {
		t.Fatalf("control: expected git to detach automatic gc, got %q", out)
	}
	if out := gc(t, Config()); strings.Contains(out, "in background") || !strings.Contains(out, "Auto packing") {
		t.Fatalf("automatic gc must run in the foreground, got %q", out)
	}
}
