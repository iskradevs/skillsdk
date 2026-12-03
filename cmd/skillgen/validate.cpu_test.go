//go:build !ci_env

package main

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/iskradevs/skillsdk/manifest"
)

func TestRunValidate_OK(t *testing.T) {
	tmp := t.TempDir()
	m := writeFile(t, tmp, "manifest.yaml", validManifestYAML)
	if err := runValidate([]string{m}, io.Discard); err != nil {
		t.Fatalf("runValidate: unexpected error: %v", err)
	}
}

func TestRunValidate_ReportsCanonicalToolIDDetails(t *testing.T) {
	tmp := t.TempDir()
	toolID := strings.Repeat("a", 65)
	raw := strings.Replace(validManifestYAML, "id: demo", "id: "+toolID, 1)
	path := writeFile(t, tmp, "manifest.yaml", raw)
	err := runValidate([]string{path}, io.Discard)
	var violation *manifest.LimitViolation
	if !errors.As(err, &violation) {
		t.Fatalf("error = %v, want *manifest.LimitViolation", err)
	}

	// Independent publish-limit example; do not compute expectations by revalidating.
	wantDetails := map[string]any{"kind": "tool_name_length", "tool": toolID, "limit": 64, "actual": 65}
	details := violation.ErrorDetails()
	for key, want := range wantDetails {
		if got := details[key]; !reflect.DeepEqual(got, want) {
			t.Fatalf("detail %s=%#v, want %#v", key, got, want)
		}
	}
}

func TestRunValidate_RejectsACL(t *testing.T) {
	tmp := t.TempDir()
	m := writeFile(t, tmp, "manifest.yaml", validManifestYAML+"acl:\n  exposure_scope: instance\n")
	err := runValidate([]string{m}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "acl") {
		t.Fatalf("expected acl error, got: %v", err)
	}
}

func TestRunValidate_RejectsBrokenManifest(t *testing.T) {
	tmp := t.TempDir()
	// Пустой bundle → manifest.Validate должен вернуть ошибку.
	broken := strings.Replace(validManifestYAML, "bundle: demo", "bundle: \"\"", 1)
	m := writeFile(t, tmp, "manifest.yaml", broken)
	if err := runValidate([]string{m}, io.Discard); err == nil {
		t.Fatal("expected validation error for empty bundle, got nil")
	}
}

func TestRunValidate_AcceptsUnknownSafeTinyGoToolchain(t *testing.T) {
	tmp := t.TempDir()
	raw := strings.Replace(validManifestYAML, "tinygo-0.41.1", "tinygo-0.42.0", 1)
	if raw == validManifestYAML {
		t.Fatal("fixture toolchain token not replaced")
	}
	m := writeFile(t, tmp, "manifest.yaml", raw)
	if err := runValidate([]string{m}, io.Discard); err != nil {
		t.Fatalf("safe toolchain token must remain structural metadata locally: %v", err)
	}

}

func TestRunValidate_RejectsUnsafeTinyGoToolchainSyntax(t *testing.T) {
	for _, toolchain := range []string{"tinygo/0.42.0", "tinygo 0.42.0", "tinygo;0.42.0"} {
		t.Run(toolchain, func(t *testing.T) {
			tmp := t.TempDir()
			raw := strings.Replace(validManifestYAML, "tinygo-0.41.1", toolchain, 1)
			m := writeFile(t, tmp, "manifest.yaml", raw)
			if err := runValidate([]string{m}, io.Discard); err == nil {
				t.Fatalf("unsafe toolchain token %q accepted", toolchain)
			}
		})
	}
}
