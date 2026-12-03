//go:build !ci_env

package main

import (
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"testing"
)

// gen должен сам создать несуществующий --out каталог.
func TestRunGen_CreatesOutDir(t *testing.T) {
	tmp := t.TempDir()
	mPath := writeFile(t, tmp, "manifest.yaml", validManifestYAML)
	out := filepath.Join(tmp, "nested", "source")

	if err := runGen([]string{"--manifest", mPath, "--out", out}, io.Discard); err != nil {
		t.Fatalf("runGen: %v", err)
	}
	generated, err := parser.ParseFile(token.NewFileSet(), filepath.Join(out, "mcphub_gen.go"), nil, parser.AllErrors)
	if err != nil {
		t.Fatalf("mcphub_gen.go is not a valid Go source file: %v", err)
	}
	if generated.Name.Name != "main" {
		t.Fatalf("generated package = %q, want main", generated.Name.Name)
	}
}
