//go:build !ci_env

package manifest

import "testing"

func TestArtifactFetchPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config map[string]any
		valid  bool
	}{
		{"legacy", nil, true},
		{"bounded", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}, "fetch_max_bytes": 20_000_000}, true},
		{"missing max", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}}, false},
		{"missing hosts", map[string]any{"fetch_max_bytes": 20_000_000}, false},
		{"empty", map[string]any{"fetch_allow_host_suffixes": []any{}, "fetch_max_bytes": 20_000_000}, false},
		{"wildcard", map[string]any{"fetch_allow_host_suffixes": []any{"*.amocrm.ru"}, "fetch_max_bytes": 20_000_000}, false},
		{"zero", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}, "fetch_max_bytes": 0}, false},
		{"fraction", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}, "fetch_max_bytes": 1.5}, false},
		{"oversized", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}, "fetch_max_bytes": 268435457}, false},
		{"unknown", map[string]any{"fetch_allow_host_suffixes": []any{"amocrm.ru"}, "fetch_max_bytes": 20_000_000, "allow_all": true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTool(Tool{ID: "download", CapabilitiesRequired: []Capability{{Name: "artifact", Config: tc.config}}})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
