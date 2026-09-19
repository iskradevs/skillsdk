package manifest

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// ArtifactFetchPolicy validates the manifest-owned artifact download boundary.
// Empty config keeps the administrator-managed provider settings path.
func ArtifactFetchPolicy(config map[string]any) ([]string, int64, error) {
	if len(config) == 0 {
		return nil, 0, nil
	}
	for key := range config {
		if key != "fetch_allow_host_suffixes" && key != "fetch_max_bytes" {
			return nil, 0, fmt.Errorf("artifact: unknown config key %q", key)
		}
	}
	suffixes, ok := toStringSlice(config["fetch_allow_host_suffixes"])
	if !ok || len(suffixes) == 0 {
		return nil, 0, fmt.Errorf("artifact: fetch_allow_host_suffixes must be a non-empty list")
	}
	for _, suffix := range suffixes {
		if err := validateHostSuffix(suffix); err != nil {
			return nil, 0, fmt.Errorf("artifact: %w", err)
		}
	}
	raw, err := json.Marshal(config["fetch_max_bytes"])
	if err != nil {
		return nil, 0, fmt.Errorf("artifact: invalid fetch_max_bytes")
	}
	max, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || max <= 0 || max > 256<<20 {
		return nil, 0, fmt.Errorf("artifact: fetch_max_bytes must be an integer in 1..268435456")
	}
	return suffixes, max, nil
}
