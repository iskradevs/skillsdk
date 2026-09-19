package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/iskradevs/skillsdk/manifest"
)

type bundleInput struct {
	name string
	data []byte
}

// runPack структурно валидирует bundle и собирает плоский source.zip:
// без *_test.go и подкаталогов, с go.mod (переименовывая go.mod.txt).
// Compile/type-проверка выполняется сервером во время publish/prepublish.
// usage: skillgen pack <dir>
func runPack(args []string, stdout io.Writer) error {
	dir := "."
	if len(args) > 0 && args[0] != "" {
		dir = args[0]
	}
	outPath := filepath.Join(dir, "source.zip")
	if err := invalidateGeneratedArchive(outPath); err != nil {
		return err
	}
	inputs, err := loadBundleInputs(dir)
	if err != nil {
		return err
	}
	if err := writeFlatZip(outPath, inputs); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s; структурная проверка OK, исходник не компилировался локально — TinyGo compile/type validation выполняется во время publish/prepublish\n", outPath)
	return nil
}

func invalidateGeneratedArchive(outPath string) error {
	info, err := os.Lstat(outPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lstat previous source.zip: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("previous source.zip is a directory")
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("previous source.zip has unsupported file type %s", info.Mode().Type())
	}
	quarantineDir, err := os.MkdirTemp(filepath.Dir(outPath), ".source.zip.invalid-*")
	if err != nil {
		return fmt.Errorf("create source.zip quarantine: %w", err)
	}
	defer os.RemoveAll(quarantineDir)
	if err := os.Rename(outPath, filepath.Join(quarantineDir, "source.zip")); err != nil {
		return fmt.Errorf("invalidate previous source.zip: %w", err)
	}
	return nil
}

// loadBundleInputs — единая локальная structural boundary для check и pack.
// Она читает каждый выбранный файл один раз, проверяет те же байты и возвращает
// их pack-у без промежуточной compiler staging area.
func loadBundleInputs(dir string) ([]bundleInput, error) {
	manifestPath := filepath.Join(dir, "manifest.yaml")
	if err := runValidate([]string{manifestPath}, io.Discard); err != nil {
		return nil, fmt.Errorf("manifest check failed: %w", err)
	}
	picked, names, err := pickSourceFiles(filepath.Join(dir, "source"))
	if err != nil {
		return nil, err
	}
	inputs := make([]bundleInput, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(picked[name])
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", picked[name], err)
		}
		if _, err := manifest.ValidateSourceFile(name, len(data)); err != nil {
			return nil, fmt.Errorf("validate source file: %w", err)
		}
		inputs = append(inputs, bundleInput{name: name, data: data})
	}
	return inputs, nil
}

// pickSourceFiles выбирает ровно те входы, которые попадут в source.zip.
func pickSourceFiles(src string) (map[string]string, []string, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return nil, nil, fmt.Errorf("read source dir: %w", err)
	}
	picked := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			return nil, nil, fmt.Errorf("source/ must be flat: unexpected subdirectory %q", name)
		}
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		zipName := name
		if name == "go.mod.txt" {
			zipName = "go.mod"
		}
		if previous, ok := picked[zipName]; ok {
			return nil, nil, fmt.Errorf("source/ entries %q and %q map to the same archive name %q", filepath.Base(previous), name, zipName)
		}
		picked[zipName] = filepath.Join(src, name)
	}

	for _, required := range []string{"main.go", "mcphub_gen.go", "go.mod"} {
		if _, ok := picked[required]; !ok {
			return nil, nil, fmt.Errorf("missing %s in source/ (run skillgen gen / init first)", required)
		}
	}
	names := make([]string, 0, len(picked))
	for name := range picked {
		names = append(names, name)
	}
	sort.Strings(names)
	return picked, names, nil
}

func writeFlatZip(outPath string, inputs []bundleInput) error {
	if info, err := os.Lstat(outPath); err == nil && info.IsDir() {
		return fmt.Errorf("previous source.zip is a directory; expected a regular file or symlink")
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("lstat previous source.zip: %w", err)
	}
	zf, err := os.CreateTemp(filepath.Dir(outPath), ".source.zip-*")
	if err != nil {
		return fmt.Errorf("create zip: %w", err)
	}
	tmpPath := zf.Name()
	defer zf.Close()
	defer os.Remove(tmpPath)

	zw := zip.NewWriter(zf)
	for _, input := range inputs {
		header := &zip.FileHeader{Name: input.name, Method: zip.Deflate}
		header.Modified = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)
		header.SetMode(0o644)
		writer, err := zw.CreateHeader(header)
		if err != nil {
			return fmt.Errorf("zip entry %s: %w", input.name, err)
		}
		if _, err := writer.Write(input.data); err != nil {
			return fmt.Errorf("write %s: %w", input.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("close zip: %w", err)
	}
	if err := zf.Close(); err != nil {
		return fmt.Errorf("close zip file: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return fmt.Errorf("publish zip: %w", err)
	}
	return nil
}
