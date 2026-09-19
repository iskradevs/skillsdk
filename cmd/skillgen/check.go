package main

import (
	"fmt"
	"io"
)

// runCheck выполняет только быстрый структурный preflight локального bundle.
// Compile/type-проверка принадлежит серверному publish/prepublish pipeline.
// usage: skillgen check <dir>
func runCheck(args []string, stdout io.Writer) error {
	dir := "."
	if len(args) > 0 && args[0] != "" {
		dir = args[0]
	}
	if _, err := loadBundleInputs(dir); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "структурная проверка OK; исходник не компилировался локально — TinyGo compile/type validation выполняется во время publish/prepublish")
	return nil
}
