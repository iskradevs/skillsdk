package main

import (
	"fmt"
	"io"

	"github.com/iskradevs/skillsdk/manifest"
)

// runValidate проверяет манифест структурно и запрещает author-acl. Локальный
// SDK не запускает и не опрашивает TinyGo: compiler oracle находится на сервере.
func runValidate(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: skillgen validate <manifest.yaml>")
	}
	m, raw, err := loadManifest(args[0])
	if err != nil {
		return err
	}
	if manifestHasACL(raw) {
		return fmt.Errorf("manifest has an acl block: authors must not set acl; the platform assigns scope on upload (remove it)")
	}
	// Платформа проставляет acl.exposure_scope при ingest ДО manifest.Validate,
	// а validateACL вызывается безусловно. Поэтому локально подставляем валидный
	// stub, чтобы прогнать структурную проверку остального — author-acl уже
	// отвергнут выше.
	m.ACL = manifest.ACL{ExposureScope: "instance"}
	if err := manifest.ValidateForPublish(&m); err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	fmt.Fprintln(stdout, "manifest OK; TinyGo compile/type validation выполняется во время publish/prepublish")
	return nil
}
