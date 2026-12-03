// Command skillgen is the author tool from the Iskra Skill SDK: it generates the
// guest SDK (mcphub_gen.go) from a manifest, mirroring `mcphub gen`. It needs no
// server config — only a manifest file.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"github.com/iskradevs/skillsdk/codegen"
	"github.com/iskradevs/skillsdk/manifest"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	var err error
	switch cmd {
	case "gen":
		err = runGen(args[1:], stdout)
	case "init":
		err = runInit(args[1:], stdout)
	case "validate":
		err = runValidate(args[1:], stdout)
	case "pack":
		err = runPack(args[1:], stdout)
	case "check":
		err = runCheck(args[1:], stdout)
	case "version":
		fmt.Fprintln(stdout, versionString())
		return 0
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "skillgen %s: %v\n", cmd, err)
		return 1
	}
	return 0
}

const usage = `usage:
  skillgen init <bundle> [dir]                 scaffold a new skill
  skillgen gen --manifest m.yaml --out dir     (re)generate mcphub_gen.go
  skillgen validate <manifest.yaml>            validate manifest structure (no acl)
  skillgen check <dir>                         validate manifest/source/resources locally
  skillgen pack <dir>                          structurally validate and build source.zip; compile at publish
  skillgen version`

// runGen reads a manifest, generates the guest SDK and writes <out>/mcphub_gen.go.
func runGen(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "path to manifest.yaml")
	outDir := fs.String("out", "", "output directory for mcphub_gen.go")
	pkg := fs.String("package", "main", "guest package name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" || *outDir == "" {
		return fmt.Errorf("gen requires --manifest and --out")
	}
	raw, err := os.ReadFile(*manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var m manifest.Manifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	src, err := codegen.Generate(m, *pkg)
	if err != nil {
		return fmt.Errorf("generate: %w", err)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return fmt.Errorf("create out dir: %w", err)
	}
	outPath := filepath.Join(*outDir, "mcphub_gen.go")
	if err := os.WriteFile(outPath, src, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	fmt.Fprintf(stdout, "wrote %s (%d bytes)\n", outPath, len(src))
	return nil
}
