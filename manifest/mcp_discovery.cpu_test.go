//go:build !ci_env

package manifest

import "testing"

func sdkMCPDiscoveryManifest() *Manifest {
	m := validFixture()
	m.Secrets = []Secret{{Slot: "oauth_mcp_work", Scope: "profile", Writable: false}}
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "mcp", Config: map[string]any{
		"endpoint": "HTTPS://HUB.EXAMPLE.COM:443/mcp",
		"auth":     map[string]any{"kind": "oauth", "connection": "work"},
		"tools":    []string{"search"},
	}}}
	return m
}

func TestMCPOAuthDiscovery_DeclaredConnectionAccepted(t *testing.T) {
	m := sdkMCPDiscoveryManifest()
	if err := Validate(m); err != nil {
		t.Fatalf("SDK rejected a declared MCP OAuth connection: %v", err)
	}
	cfg, err := ParseMCPCapabilityConfig(m.Tools[0].CapabilitiesRequired[0].Config)
	if err != nil || cfg.Endpoint != "https://hub.example.com/mcp" || cfg.Auth.Provider != "mcp_work" {
		t.Fatalf("SDK connection binding = %+v, err=%v", cfg, err)
	}
}

func TestMCPOAuthDiscovery_RequiresOneReadOnlyProfileSlot(t *testing.T) {
	for name, change := range map[string]func(*Manifest){
		"undeclared":         func(m *Manifest) { m.Secrets = nil },
		"implicit scope":     func(m *Manifest) { m.Secrets[0].Scope = "" },
		"organization scope": func(m *Manifest) { m.Secrets[0].Scope = "org" },
		"writable":           func(m *Manifest) { m.Secrets[0].Writable = true },
		"duplicate":          func(m *Manifest) { m.Secrets = append(m.Secrets, m.Secrets[0]) },
		"settings collision": func(m *Manifest) {
			m.Settings = []SettingsGroup{{Group: "oauth_mcp", Scopes: []string{"profile"}, Secrets: []SettingsSecret{{Name: "work"}}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := sdkMCPDiscoveryManifest()
			change(m)
			if err := Validate(m); err == nil {
				t.Fatal("SDK accepted an unsafe MCP OAuth slot binding")
			}
		})
	}
}

func TestMCPOAuthDiscovery_ConnectionBindsOneEndpoint(t *testing.T) {
	m := sdkMCPDiscoveryManifest()
	other := m.Tools[0]
	other.ID = "other"
	other.CapabilitiesRequired = []Capability{{Name: "mcp", Config: map[string]any{
		"endpoint": "https://other.example.com/mcp",
		"auth":     map[string]any{"kind": "oauth", "connection": "work"},
	}}}
	m.Tools = append(m.Tools, other)
	if err := Validate(m); err == nil {
		t.Fatal("SDK accepted two endpoints for one OAuth connection")
	}
}

func TestMCPOAuthDiscovery_ResourceCoverage(t *testing.T) {
	for _, tc := range []struct {
		resource, endpoint string
		want               bool
	}{
		{"HTTPS://HUB.EXAMPLE.COM:443/mcp", "https://hub.example.com/mcp/tools", true},
		{"https://hub.example.com/", "https://hub.example.com/mcp", true},
		{"https://hub.example.com/mcp", "https://hub.example.com/mcpx", false},
		{"https://other.example.com/mcp", "https://hub.example.com/mcp", false},
		{"https://hub.example.com/mcp%2Fteam", "https://hub.example.com/mcp%2Fteam", true},
		{"https://hub.example.com/mcp%2Fteam", "https://hub.example.com/mcp%2Fteam/tools", false},
		{"https://hub.example.com/mcp", "https://hub.example.com/mcp/../other", false},
	} {
		if got := MCPResourceCoversEndpoint(tc.resource, tc.endpoint); got != tc.want {
			t.Errorf("resource %q coverage of %q = %v, want %v", tc.resource, tc.endpoint, got, tc.want)
		}
	}
}
