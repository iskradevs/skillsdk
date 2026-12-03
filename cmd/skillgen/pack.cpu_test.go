//go:build !ci_env

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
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

// Read complete native ZIP entries: io.ReadAll also verifies stored CRC at EOF.
func packedFiles(t *testing.T, path string) map[string]string {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	files := map[string]string{}
	for _, file := range reader.File {
		if _, duplicate := files[file.Name]; duplicate {
			t.Fatalf("duplicate ZIP entry %s", file.Name)
		}
		if !file.Mode().IsRegular() {
			t.Fatalf("nonregular ZIP entry %s", file.Name)
		}
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(entry)
		closeErr := entry.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		files[file.Name] = string(data)
	}
	return files
}
func assertPackRoot(t *testing.T, dir string, want []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bundle root=%v want=%v (stale/temp archive must not remain)", got, want)
	}
}

func TestRunPack_FlatNoTestsRenamesGoMod(t *testing.T) {
	dir := setupBundle(t)
	const main = `//go:build tinygo

package main

func main() {}
`
	const generated = `//go:build tinygo

package main

const abiVersion = 7
`
	const skill = `package main

const value = "archive payload"
`
	const binary = "\x00\xffzip-payload\x00"
	writeFile(t, dir, "source/main.go", main)
	writeFile(t, dir, "source/mcphub_gen.go", generated)
	writeFile(t, dir, "source/skill.go", skill)
	writeFile(t, dir, "source/payload.bin", binary)
	writeFile(t, dir, "source.zip", "previous archive")
	if err := runPack([]string{dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"go.mod": "module mcphubguest/demo\n\ngo 1.26\n", "main.go": main, "mcphub_gen.go": generated, "skill.go": skill, "payload.bin": binary}
	if got := packedFiles(t, filepath.Join(dir, "source.zip")); !reflect.DeepEqual(got, want) {
		t.Fatalf("packed files=%q want=%q", got, want)
	}
	assertPackRoot(t, dir, []string{"manifest.yaml", "source", "source.zip"})
}

func TestRunPack_TypeErrorIsStructuralOnly(t *testing.T) {
	dir := setupBundle(t)
	const broken = `package main

func broken() ([]byte, string) {
	return []byte("broken"), error(nil)
}
`
	writeFile(t, dir, "source/skill.go", broken)
	var output bytes.Buffer

	if err := runPack([]string{dir}, &output); err != nil {
		t.Fatalf("runPack must not compile source locally: %v", err)
	}
	if got := output.String(); !strings.Contains(got, "не компилировался локально") || !strings.Contains(got, "publish/prepublish") {
		t.Fatalf("output = %q, want honest remote compilation notice", got)
	}
	if got := packedFiles(t, filepath.Join(dir, "source.zip"))["skill.go"]; got != broken {
		t.Fatalf("structural pack changed invalid compiler input: %q", got)
	}
}

// One native filesystem journey: the accepted boundary archive is the very
// archive which must be invalidated when a later author edit becomes too large.
func TestRunPack_ResourceLimitAndInvalidation(t *testing.T) {
	dir := setupBundle(t)
	const name = "template-library.md"
	const limit = 65536
	allowed := strings.Repeat("x", limit)
	writeFile(t, dir, "source/"+name, allowed)
	if err := runPack([]string{dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := packedFiles(t, filepath.Join(dir, "source.zip"))[name]; got != allowed {
		t.Fatal("accepted boundary resource missing/changed")
	}
	writeFile(t, dir, "source/"+name, allowed+"x")
	err := runPack([]string{dir}, io.Discard)
	var violation *manifest.LimitViolation
	if !errors.As(err, &violation) {
		t.Fatalf("err=%v want *manifest.LimitViolation", err)
	}
	want := manifest.LimitViolation{Kind: "resource_file_size", Subject: name, Limit: 65536, Actual: 65537}
	if *violation != want {
		t.Fatalf("violation=%+v want=%+v", *violation, want)
	}
	details := map[string]any{"kind": "resource_file_size", "file": name, "limit": 65536, "actual": 65537}
	if !reflect.DeepEqual(violation.ErrorDetails(), details) {
		t.Fatalf("details=%#v want=%#v", violation.ErrorDetails(), details)
	}
	if _, err := os.Lstat(filepath.Join(dir, "source.zip")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid author edit retained stale archive: %v", err)
	}
	assertPackRoot(t, dir, []string{"manifest.yaml", "source"})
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
	if !info.Mode().IsRegular() {
		t.Fatal("new source.zip must be a regular archive, not the previous symlink")
	}
	want := map[string]string{"go.mod": "module mcphubguest/demo\n\ngo 1.26\n", "main.go": "//go:build tinygo\n\npackage main\n", "mcphub_gen.go": "//go:build tinygo\n\npackage main\n", "skill.go": "package main\n"}
	if got := packedFiles(t, outPath); !reflect.DeepEqual(got, want) {
		t.Fatalf("symlink replacement differs from source input: %q", got)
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
	if err := os.Remove(filepath.Join(dir, "source", "mcphub_gen.go")); err != nil {
		t.Fatal(err)
	}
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
	want := map[string]string{"go.mod": "module mcphubguest/demo\n\ngo 1.26\n", "main.go": "//go:build tinygo\n\npackage main\n", "mcphub_gen.go": "//go:build tinygo\n\npackage main\n", "skill.go": "package main\n"}
	for _, dir := range []string{first, second} {
		if got := packedFiles(t, filepath.Join(dir, "source.zip")); !reflect.DeepEqual(got, want) {
			t.Fatalf("deterministic but wrong archive: %q", got)
		}
	}
}
