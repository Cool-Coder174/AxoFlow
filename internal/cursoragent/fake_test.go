package cursoragent

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// buildFakeAgent compiles a small Go program that mimics the `agent` CLI:
// it writes a fixed NDJSON transcript to stdout, echoes a line to stderr,
// and exits with a code determined by an environment variable. Tests
// substitute this binary into a Runner via WithBinary so we exercise the
// full spawn/parse/persist path without depending on the real agent CLI
// or on any credentials.
func buildFakeAgent(t *testing.T) string {
	t.Helper()
	src := `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

func main() {
	_, _ = io.ReadAll(os.Stdin)
	events := []map[string]string{
		{"type": "assistant_message", "content": "planning steps"},
		{"type": "edit", "content": "modified internal/foo/foo.go"},
		{"type": "assistant_message", "content": "all done"},
	}
	for _, ev := range events {
		buf, _ := json.Marshal(ev)
		fmt.Println(string(buf))
		time.Sleep(5 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "fake-agent debug: complete")
	if code, err := strconv.Atoi(os.Getenv("FAKE_AGENT_EXIT")); err == nil && code != 0 {
		os.Exit(code)
	}
}
`
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write fake source: %v", err)
	}
	binName := "agent"
	if runtime.GOOS == "windows" {
		binName = "agent.exe"
	}
	binPath := filepath.Join(dir, binName)
	cmd := exec.Command("go", "build", "-o", binPath, srcPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile fake agent: %v\n%s", err, out)
	}
	return binPath
}

// putBinaryOnPath prepends dir to PATH for the duration of the test so
// exec.LookPath resolves the fake binary. Restores the previous PATH on
// cleanup.
func putBinaryOnPath(t *testing.T, dir string) {
	t.Helper()
	orig := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	if err := os.Setenv("PATH", dir+sep+orig); err != nil {
		t.Fatalf("set PATH: %v", err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", orig) })
}

// stripExt trims a .exe suffix so tests referring to the binary name
// remain portable.
func stripExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}
