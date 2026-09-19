package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/iskradevs/skillsdk/manifest"
)

func setupBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "manifest.yaml", validManifestYAML)
	writeFile(t, dir, "source/main.go", "//go:build tinygo\n\npackage main\n")
	writeFile(t, dir, "source/mcphub_gen.go", "//go:build tinygo\n\npackage main\n")
	writeFile(t, dir, "source/skill.go", "package main\n")
	writeFile(t, dir, "source/skill_test.go", "package main\n")
	writeFile(t, dir, "source/go.mod.txt", "module mcphubguest/demo\n\ngo 1.26\n")
	return dir
}

func zipNames(t *testing.T, path string) []string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer r.Close()
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

func TestRunPack_FlatNoTestsRenamesGoMod(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, "source.zip", "previous archive")
	if err := runPack([]string{dir}, io.Discard); err != nil {
		t.Fatalf("runPack: %v", err)
	}
	got := zipNames(t, filepath.Join(dir, "source.zip"))
	want := []string{"go.mod", "main.go", "mcphub_gen.go", "skill.go"}
	if len(got) != len(want) {
		t.Fatalf("zip entries = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("zip entries = %v, want %v", got, want)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "source.zip.invalid")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful pack left source.zip.invalid: %v", err)
	}
}

func TestRunPack_TypeErrorIsStructuralOnly(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, "source/skill.go", `package main

func broken() ([]byte, string) {
	return []byte("broken"), error(nil)
}
`)
	var output bytes.Buffer

	if err := runPack([]string{dir}, &output); err != nil {
		t.Fatalf("runPack must not compile source locally: %v", err)
	}
	if got := output.String(); !strings.Contains(got, "не компилировался локально") || !strings.Contains(got, "publish/prepublish") {
		t.Fatalf("output = %q, want honest remote compilation notice", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "source.zip")); err != nil {
		t.Fatalf("source.zip must be created after structural success: %v", err)
	}
}

func TestRunPack_ResourceLimit(t *testing.T) {
	t.Run("limit passes", func(t *testing.T) {
		dir := setupBundle(t)
		writeFile(t, dir, "source/template-library.md", strings.Repeat("x", manifest.MaxResourceFileBytes))

		if err := runPack([]string{dir}, io.Discard); err != nil {
			t.Fatalf("runPack at resource limit: %v", err)
		}
	})

	t.Run("oversized fails with canonical details", func(t *testing.T) {
		dir := setupBundle(t)
		const name = "template-library.md"
		size := manifest.MaxResourceFileBytes + 1
		writeFile(t, dir, "source/"+name, strings.Repeat("x", size))

		err := runPack([]string{dir}, io.Discard)
		var gotViolation *manifest.LimitViolation
		if !errors.As(err, &gotViolation) {
			t.Fatalf("error = %v, want *manifest.LimitViolation", err)
		}
		_, wantErr := manifest.ValidateSourceFile(name, size)
		var wantViolation *manifest.LimitViolation
		if !errors.As(wantErr, &wantViolation) {
			t.Fatalf("canonical error = %v, want *manifest.LimitViolation", wantErr)
		}
		if got, want := gotViolation.ErrorDetails(), wantViolation.ErrorDetails(); !reflect.DeepEqual(got, want) {
			t.Fatalf("ErrorDetails() = %#v, want %#v", got, want)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "source.zip")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("source.zip should not exist after resource validation failure: %v", statErr)
		}
	})
}

func TestRunPack_InvalidatesPreviousArchiveBeforeValidation(t *testing.T) {
	dir := setupBundle(t)
	outPath := filepath.Join(dir, "source.zip")
	if err := runPack([]string{dir}, io.Discard); err != nil {
		t.Fatalf("initial runPack: %v", err)
	}
	writeFile(t, dir, "source/oversized.md", strings.Repeat("x", manifest.MaxResourceFileBytes+1))

	if err := runPack([]string{dir}, io.Discard); err == nil {
		t.Fatal("repack should fail for oversized resource")
	}
	if _, err := os.Lstat(outPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed repack left a stale generated source.zip: %v", err)
	}
}

func TestRunPack_DoesNotFollowSourceZipSymlink(t *testing.T) {
	dir := setupBundle(t)
	target := filepath.Join(t.TempDir(), "author-notes.txt")
	const original = "do not overwrite\n"
	if err := os.WriteFile(target, []byte(original), 0o600); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}
	outPath := filepath.Join(dir, "source.zip")
	if err := os.Symlink(target, outPath); err != nil {
		t.Fatalf("symlink source.zip: %v", err)
	}

	if err := runPack([]string{dir}, io.Discard); err != nil {
		t.Fatalf("runPack: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read symlink target: %v", err)
	}
	if string(got) != original {
		t.Fatalf("source.zip invalidation followed symlink: target = %q", got)
	}
	info, err := os.Lstat(outPath)
	if err != nil {
		t.Fatalf("lstat source.zip: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("new source.zip must be a regular archive, not the previous symlink")
	}
}

func TestRunPack_DoesNotDeleteSourceZipDirectory(t *testing.T) {
	dir := setupBundle(t)
	outPath := filepath.Join(dir, "source.zip")
	if err := os.Mkdir(outPath, 0o700); err != nil {
		t.Fatalf("mkdir source.zip: %v", err)
	}
	const sentinel = "author data\n"
	writeFile(t, outPath, "notes.txt", sentinel)

	err := runPack([]string{dir}, io.Discard)
	if err == nil {
		t.Fatal("runPack should reject a source.zip directory")
	}
	if got := err.Error(); !strings.Contains(got, "source.zip") || !strings.Contains(got, "directory") {
		t.Fatalf("error = %q, want source.zip directory diagnostic", got)
	}
	got, readErr := os.ReadFile(filepath.Join(outPath, "notes.txt"))
	if readErr != nil {
		t.Fatalf("read preserved source.zip directory: %v", readErr)
	}
	if string(got) != sentinel {
		t.Fatalf("source.zip directory contents = %q, want %q", got, sentinel)
	}
}

func TestRunPack_RejectsSubdir(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, "source/sub/extra.go", "package main\n")
	if err := runPack([]string{dir}, io.Discard); err == nil {
		t.Fatal("expected error on nested subdir in source/")
	}
}

func TestRunPack_RejectsBackslashFilename(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, `source/bad\name.go`, "package main\n")
	err := runPack([]string{dir}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "backslash") {
		t.Fatalf("error = %v, want backslash diagnostic", err)
	}
}

func TestRunPack_RequiresGenerated(t *testing.T) {
	dir := setupBundle(t)
	os.Remove(filepath.Join(dir, "source", "mcphub_gen.go"))
	if err := runPack([]string{dir}, io.Discard); err == nil {
		t.Fatal("expected error when mcphub_gen.go missing")
	}
}

func TestRunPack_RejectsGoModArchiveNameCollision(t *testing.T) {
	dir := setupBundle(t)
	writeFile(t, dir, "source/go.mod", "module mcphubguest/other\n\ngo 1.26\n")

	err := runPack([]string{dir}, io.Discard)
	if err == nil {
		t.Fatal("runPack accepted both go.mod and go.mod.txt")
	}
	if got := err.Error(); !strings.Contains(got, "go.mod") || !strings.Contains(got, "go.mod.txt") {
		t.Fatalf("error = %q, want both colliding source names", got)
	}
}

func TestRunPack_DeterministicAcrossFilesystemMetadata(t *testing.T) {
	first := setupBundle(t)
	second := setupBundle(t)
	oldTime := time.Unix(946684800, 0)
	newTime := time.Unix(1893456000, 0)
	for _, name := range []string{"main.go", "mcphub_gen.go", "skill.go", "go.mod.txt"} {
		firstPath := filepath.Join(first, "source", name)
		secondPath := filepath.Join(second, "source", name)
		if err := os.Chtimes(firstPath, oldTime, oldTime); err != nil {
			t.Fatalf("chtimes first %s: %v", name, err)
		}
		if err := os.Chtimes(secondPath, newTime, newTime); err != nil {
			t.Fatalf("chtimes second %s: %v", name, err)
		}
		if err := os.Chmod(firstPath, 0o600); err != nil {
			t.Fatalf("chmod first %s: %v", name, err)
		}
		if err := os.Chmod(secondPath, 0o755); err != nil {
			t.Fatalf("chmod second %s: %v", name, err)
		}
	}

	if err := runPack([]string{first}, io.Discard); err != nil {
		t.Fatalf("first runPack: %v", err)
	}
	if err := runPack([]string{second}, io.Discard); err != nil {
		t.Fatalf("second runPack: %v", err)
	}
	firstZip, err := os.ReadFile(filepath.Join(first, "source.zip"))
	if err != nil {
		t.Fatalf("read first zip: %v", err)
	}
	secondZip, err := os.ReadFile(filepath.Join(second, "source.zip"))
	if err != nil {
		t.Fatalf("read second zip: %v", err)
	}
	if !bytes.Equal(firstZip, secondZip) {
		t.Fatal("identical logical bundles produced different source.zip bytes")
	}
}
