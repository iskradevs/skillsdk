//go:build !ci_env

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCheck_TypeErrorIsStructuralOnly(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, "source/skill.go", `package main

func broken() ([]byte, string) {
	return []byte("broken"), error(nil)
}
`)

	var output bytes.Buffer
	if err := runCheck([]string{dir}, &output); err != nil {
		t.Fatalf("runCheck must not compile source locally: %v", err)
	}
	got := output.String()
	if !strings.Contains(got, "не компилировался локально") || !strings.Contains(got, "publish/prepublish") {
		t.Fatalf("output = %q, want honest remote compilation notice", got)
	}
}

func TestRunCLI_CheckReportsStructuralSuccess(t *testing.T) {
	dir := setupBundle(t)
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"check", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "publish/prepublish") {
		t.Fatalf("stdout = %q, want remote compilation notice", stdout.String())
	}
}

func TestMain(m *testing.M) {
	poisonDir, err := os.MkdirTemp("", "skillgen-no-tinygo-")
	if err != nil {
		panic(err)
	}
	sentinel := filepath.Join(poisonDir, "invoked")
	bin := filepath.Join(poisonDir, "tinygo")
	script := "#!/bin/sh\nprintf invoked > '" + sentinel + "'\nexit 99\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		panic(err)
	}
	originalPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", poisonDir+string(os.PathListSeparator)+originalPath); err != nil {
		panic(err)
	}

	code := m.Run()
	if _, err := os.Stat(sentinel); err == nil {
		_, _ = io.WriteString(os.Stderr, "skillgen tests invoked TinyGo locally\n")
		code = 1
	} else if !os.IsNotExist(err) {
		_, _ = io.WriteString(os.Stderr, "cannot inspect TinyGo sentinel: "+err.Error()+"\n")
		code = 1
	}
	_ = os.Setenv("PATH", originalPath)
	_ = os.RemoveAll(poisonDir)
	os.Exit(code)
}
