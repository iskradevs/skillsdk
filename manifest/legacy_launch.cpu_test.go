//go:build !ci_env

package manifest

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestLaunchLegacyCleanupKeyRemainsReadable(t *testing.T) {
	base, err := yaml.Marshal(&Manifest{
		SchemaVersion: CurrentSchemaVersion,
		Bundle:        "legacy-launch",
		Version:       "1.0.0",
		Source:        Source{Language: "markdown"},
		Runtime:       Runtime{Kind: "prompt"},
		ACL:           ACL{ExposureScope: "instance"},
		Tools:         []Tool{{ID: "run", BodyFile: "run.md"}},
		Launch:        &Launch{Title: "Run", Prompt: "Run now"},
	})
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	raw := strings.Replace(string(base), "launch:\n", "launch:\n    cleanup: true\n", 1)
	var m Manifest
	if err := yaml.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("legacy cleanup key rejected: %v", err)
	}
	if err := Validate(&m); err != nil {
		t.Fatalf("legacy launch rejected: %v", err)
	}
	if m.Launch.Title != "Run" || m.Launch.Prompt != "Run now" {
		t.Fatalf("launch fields = %+v", m.Launch)
	}
	encoded, err := yaml.Marshal(&m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(encoded), "cleanup") {
		t.Fatalf("cleanup persisted in typed manifest:\n%s", encoded)
	}
}
