//go:build !ci_env

package main

import (
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestRunInit_Scaffold(t *testing.T) {
	tmp := t.TempDir()
	if err := runInit([]string{"demo", tmp}, io.Discard); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	for _, f := range []string{
		"manifest.yaml",
		"source/main.go",
		"source/skill.go",
		"source/skill_test.go",
		"source/go.mod",
		"source/mcphub_gen.go",
	} {
		path := filepath.Join(tmp, "demo", f)
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("missing %s: %v", f, err)
			continue
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			t.Errorf("%s must be a nonempty regular file", f)
		}
		if strings.HasSuffix(f, ".go") {
			if _, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.AllErrors); err != nil {
				t.Errorf("invalid generated Go syntax in %s: %v", f, err)
			}
		}
	}
	// Манифест без acl и проходит author-валидацию (runValidate подставляет
	// acl-stub внутри, как платформенный ingest).
	mPath := filepath.Join(tmp, "demo", "manifest.yaml")
	raw, err := os.ReadFile(mPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if _, hasACL := manifest["acl"]; hasACL {
		t.Error("scaffolded manifest must not contain acl")
	}
	if err := runCheck([]string{filepath.Join(tmp, "demo")}, io.Discard); err != nil {
		t.Errorf("scaffolded bundle failed structural check: %v", err)
	}
}

func TestRunInit_RefusesNonEmptyDir(t *testing.T) {
	tmp := t.TempDir()
	existing := writeFile(t, filepath.Join(tmp, "demo"), "existing.txt", "x")
	if err := runInit([]string{"demo", tmp}, io.Discard); err == nil {
		t.Fatal("expected refusal on non-empty target dir")
	}
	raw, err := os.ReadFile(existing)
	if err != nil || string(raw) != "x" {
		t.Fatalf("refusal changed the existing file: content=%q err=%v", raw, err)
	}
	entries, err := os.ReadDir(filepath.Dir(existing))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "existing.txt" {
		t.Fatalf("refusal changed existing directory entries: %v", entries)
	}
}
