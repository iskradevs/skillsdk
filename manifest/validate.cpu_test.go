//go:build !ci_env

package manifest

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// validFixture returns a minimal, fully valid manifest. Each test mutates a
// single field to assert one validation rule.
func validFixture() *Manifest {
	return &Manifest{
		SchemaVersion: 1,
		Bundle:        "my-tool",
		Version:       "1.0.0",
		Author:        "Acme <ops@acme.com>",
		Description:   "Sends Slack messages",
		License:       "Apache-2.0",
		Source: Source{
			Language:  "go-tinygo",
			Toolchain: "tinygo-0.41.1",
		},
		Runtime: Runtime{
			Kind:   "wasm-per-call",
			Quotas: Quotas{TimeoutS: 30, MemoryMB: 128, CPUMs: 5000},
		},
		Tools: []Tool{{
			ID:          "slack_post",
			Description: "Post message to Slack channel",
			InputSchema: map[string]any{"type": "object"},
			CapabilitiesRequired: []Capability{
				{Name: "http", Config: map[string]any{"allow_hosts": []any{"api.slack.com"}}},
				{Name: "secret"},
			},
		}},
		ACL: ACL{ExposureScope: "instance"},
		Secrets: []Secret{{
			Slot: "slack_token", Description: "Slack Bot OAuth token", Scope: "profile", Required: true,
		}},
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		mut     func(*Manifest)
		wantErr string
	}{
		{"baseline_ok", func(m *Manifest) {}, ""},
		{"schema_version_too_new", func(m *Manifest) { m.SchemaVersion = 2 }, "schema_version"},
		{"http_without_allow_hosts", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "http"}}
		}, "allow_hosts"},
		{"http_wildcard_host", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "http", Config: map[string]any{"allow_hosts": []any{"*"}}}}
		}, "allow_hosts"},
		{"http_timeout_minimum_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired[0].Config["timeout_s"] = 1
		}, ""},
		{"http_timeout_at_limit_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired[0].Config["timeout_s"] = 60
		}, ""},
		{"http_timeout_zero", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired[0].Config["timeout_s"] = 0
		}, "timeout_s"},
		{"http_timeout_too_large", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired[0].Config["timeout_s"] = 61
		}, "timeout_s"},
		{"http_timeout_must_be_integer", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired[0].Config["timeout_s"] = 1.5
		}, "timeout_s"},
		{"kv_installation_scope_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "installation"},
			}}
		}, ""},
		{"kv_session_scope_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "session"},
			}}
		}, ""},
		{"kv_unknown_scope", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "tenant"},
			}}
		}, "scope"},
		{"kv_unknown_config_key", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"future": true},
			}}
		}, "future"},
		// A bundle whose tools disagree on the kv scope silently gets two
		// disjoint namespaces: the writer's state is invisible to the reader.
		{"kv_scope_mixed_across_tools", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "installation"},
			}}
			m.Tools = append(m.Tools, Tool{
				ID:                   "slack_read",
				Description:          "Read stored channel state",
				InputSchema:          map[string]any{"type": "object"},
				CapabilitiesRequired: []Capability{{Name: "kv"}},
			})
		}, "scope"},
		{"kv_scope_installation_in_every_tool_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "installation"},
			}}
			m.Tools = append(m.Tools, Tool{
				ID:          "slack_read",
				Description: "Read stored channel state",
				InputSchema: map[string]any{"type": "object"},
				CapabilitiesRequired: []Capability{{
					Name: "kv", Config: map[string]any{"scope": "installation"},
				}},
			})
		}, ""},
		// Only kv-declaring tools take part: a tool without kv neither pins nor
		// breaks the bundle's namespace.
		{"kv_scope_ignores_tools_without_kv_ok", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{
				Name: "kv", Config: map[string]any{"scope": "installation"},
			}}
			m.Tools = append(m.Tools, Tool{
				ID:                   "slack_ping",
				Description:          "No storage at all",
				InputSchema:          map[string]any{"type": "object"},
				CapabilitiesRequired: []Capability{{Name: "now"}},
			})
		}, ""},
		{"bad_semver", func(m *Manifest) { m.Version = "1.x" }, "version"},
		{"container_without_idle_timeout", func(m *Manifest) {
			m.Source = Source{Language: "oci-image", OCIImage: "registry/img:tag", OCIDigest: "sha256:" + strings.Repeat("a", 64)}
			m.Runtime.Kind = "container-long-running"
			m.Runtime.IdleTimeoutS = nil
		}, "idle_timeout_s"},
		// Platform behavior skills (delivery_kind=behavior) are a first-party
		// contract outside this hub: they never reach the public manifest, SDK
		// schema or runtime. Keep "behavior" rejected as a runtime kind so the
		// allowlist cannot grow by accident.
		{"runtime_kind_behavior_rejected", func(m *Manifest) {
			m.Runtime.Kind = "behavior"
		}, "runtime.kind"},
		{"oci_without_digest", func(m *Manifest) {
			m.Source = Source{Language: "oci-image", OCIImage: "registry/img:tag"}
			m.Runtime.Kind = "container-long-running"
			idle := 300
			m.Runtime.IdleTimeoutS = &idle
		}, "oci_digest"},
		{"gotinygo_without_toolchain", func(m *Manifest) {
			m.Source.Language = "go-tinygo"
			m.Source.Toolchain = ""
		}, "toolchain"},
		{"missing_quotas_timeout", func(m *Manifest) { m.Runtime.Quotas.TimeoutS = 0 }, "timeout_s"},
		{"missing_quotas_memory", func(m *Manifest) { m.Runtime.Quotas.MemoryMB = 0 }, "memory_mb"},
		{"memory_mb_too_large", func(m *Manifest) { m.Runtime.Quotas.MemoryMB = 8192 }, "memory_mb"},
		{"timeout_s_at_limit_ok", func(m *Manifest) { m.Runtime.Quotas.TimeoutS = 1800 }, ""},
		{"timeout_s_too_large", func(m *Manifest) { m.Runtime.Quotas.TimeoutS = 1801 }, "timeout_s"},
		{"interaction_timeout_s_at_limit_ok", func(m *Manifest) { m.Runtime.Quotas.InteractionTimeoutS = 1800 }, ""},
		{"interaction_timeout_s_too_large", func(m *Manifest) { m.Runtime.Quotas.InteractionTimeoutS = 1801 }, "interaction_timeout_s"},
		{"interaction_timeout_s_negative", func(m *Manifest) { m.Runtime.Quotas.InteractionTimeoutS = -1 }, "interaction_timeout_s"},
		// A value large enough that time.Duration(timeout_s)*time.Second would
		// overflow int64 nanoseconds downstream must be rejected here, before any
		// conversion runs.
		{"timeout_s_overflow_rejected", func(m *Manifest) { m.Runtime.Quotas.TimeoutS = 1 << 40 }, "timeout_s"},
		{"missing_cpu_ms", func(m *Manifest) { m.Runtime.Quotas.CPUMs = 0 }, "cpu_ms"},
		{"acl_tenant_without_id", func(m *Manifest) {
			m.ACL.ExposureScope = "tenant"
			m.ACL.TenantID = ""
		}, "tenant_id"},
		{"max_token_ttl_negative", func(m *Manifest) { v := -1; m.Runtime.MaxTokenTTLS = &v }, "max_token_ttl_s"},
		{"toolchain_path_traversal", func(m *Manifest) { m.Source.Toolchain = "../../etc" }, "toolchain"},
		{"oci_digest_bad_format", func(m *Manifest) {
			m.Source.Language = "oci-image"
			m.Source.OCIImage = "registry/img:tag"
			m.Source.OCIDigest = "not-a-digest"
			m.Runtime.Kind = "container-long-running"
			idle := 300
			m.Runtime.IdleTimeoutS = &idle
		}, "oci_digest"},
		{"language_kind_mismatch", func(m *Manifest) {
			m.Source.Language = "oci-image"
			m.Source.OCIImage = "registry/img:tag"
			m.Source.OCIDigest = "sha256:" + strings.Repeat("a", 64)
			// runtime.kind stays wasm-per-call (from fixture) -> inconsistent
		}, "runtime.kind"},
		{"duplicate_tool_id", func(m *Manifest) {
			m.Tools = append(m.Tools, Tool{ID: m.Tools[0].ID, Description: "dup"})
		}, "slack_post"},
		{"unknown_capability", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "foobar"}}
		}, "foobar"},
		{"iskra_capability_rejected", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "iskra.llm"}}
		}, "iskra.llm"},
		// #603 layer 1: an '@' in the bundle name would let "victim@shadow" alias
		// the "victim" secret namespace via a "victim@shadow@1.0.0" claim. Reject it.
		{"bundle_with_at_rejected", func(m *Manifest) { m.Bundle = "victim@shadow" }, "bundle"},
		{"bundle_trailing_at_rejected", func(m *Manifest) { m.Bundle = "tool@" }, "bundle"},
		// skill-caps Phase 1: store quotas are non-negative (0 = unset).
		{"store_total_mb_negative", func(m *Manifest) { m.Runtime.Quotas.StoreTotalMB = -1 }, "store_total_mb"},
		{"store_max_count_negative", func(m *Manifest) { m.Runtime.Quotas.StoreMaxCount = -1 }, "store_max_count"},
		{"store_quotas_and_writable_ok", func(m *Manifest) {
			m.Runtime.Quotas.StoreTotalMB = 10
			m.Runtime.Quotas.StoreMaxCount = 5
			m.Secrets[0].Writable = true
		}, ""},
		{"describe_skill_config_valid", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "describe_skill_config"}}
		}, ""},
		{"set_skill_config_valid", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "set_skill_config"}}
		}, ""},
		{"set_skill_secret_unknown_capability", func(m *Manifest) {
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: "set_skill_secret"}}
		}, "set_skill_secret"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := validFixture()
			c.mut(m)
			err := Validate(m)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", c.wantErr)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("expected error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}

func TestValidateBackground(t *testing.T) {
	base := validFixture()
	base.Tools = append(base.Tools, Tool{ID: "fetch_now", Description: "poll upstream now"})
	base.Background = &Background{Tool: "fetch_now", IntervalS: 3600}
	if err := Validate(base); err != nil {
		t.Fatalf("valid background rejected: %v", err)
	}

	cases := []struct {
		name    string
		mut     func(*Manifest)
		wantSub string
	}{
		{"unknown_tool", func(m *Manifest) { m.Background.Tool = "nope" }, "background.tool"},
		{"interval_too_small", func(m *Manifest) { m.Background.IntervalS = 59 }, "background.interval_s"},
		{"interval_too_big", func(m *Manifest) { m.Background.IntervalS = 86401 }, "background.interval_s"},
		{"empty_tool", func(m *Manifest) { m.Background.Tool = "" }, "background.tool"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validFixture()
			m.Tools = append(m.Tools, Tool{ID: "fetch_now", Description: "poll upstream now"})
			m.Background = &Background{Tool: "fetch_now", IntervalS: 3600}
			tc.mut(m)
			err := Validate(m)
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("%s: want error with %q, got %v", tc.name, tc.wantSub, err)
			}
		})
	}
}

func TestValidate_ShowViewCapability(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "show_view"}}
	if err := Validate(m); err != nil {
		t.Fatalf("show_view should be a valid capability: %v", err)
	}
}

func TestValidate_ArtifactCapabilityAccepted(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "artifact"}}
	if err := Validate(m); err != nil {
		t.Fatalf("artifact capability must be accepted: %v", err)
	}
}

func TestValidate_RunFilesCapabilityAccepted(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "run_files"}}
	if err := Validate(m); err != nil {
		t.Fatalf("run_files capability must be accepted: %v", err)
	}
}

func TestValidate_CreateSkillCapabilityAllowed(t *testing.T) {
	m := &Manifest{
		SchemaVersion: 1,
		Bundle:        "skill-god",
		Version:       "1.0.0",
		Source:        Source{Language: "go-tinygo", Toolchain: "tinygo-0.41.1"},
		Runtime:       Runtime{Kind: "wasm-per-call", Quotas: Quotas{TimeoutS: 90, MemoryMB: 128, CPUMs: 5000, InteractionTimeoutS: 300}},
		Tools: []Tool{{
			ID: "create_skill_wizard", Description: "create a text skill",
			CapabilitiesRequired: []Capability{{Name: "request_input"}, {Name: "create_skill"}},
		}},
		ACL: ACL{ExposureScope: "instance"},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("create_skill must be an allowed capability, got: %v", err)
	}
}

func TestValidate_ManagementCapabilitiesAccepted(t *testing.T) {
	for _, name := range []string{"list_skills", "set_skill_mode", "delete_skill", "update_skill", "move_skill_to_org", "open_secrets_ui"} {
		m := validFixture()
		m.Tools[0].CapabilitiesRequired = []Capability{{Name: name}}
		if err := Validate(m); err != nil {
			t.Errorf("known public capability %q rejected: %v", name, err)
		}
	}
}

func TestValidate_MarketAndStatusCapabilitiesAccepted(t *testing.T) {
	for _, c := range []string{
		"market_search", "market_detail", "market_install", "market_uninstall",
		"market_update_pin", "market_set_groups", "market_publish", "market_cancel_publish",
		"market_delist", "market_author_status", "list_submissions", "cancel_submission", "hide_submission", "build_status",
		"submission_status",
	} {
		t.Run(c, func(t *testing.T) {
			m := validFixture()
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: c}}
			if err := Validate(m); err != nil {
				t.Fatalf("корректный манифест с %s отклонён: %v", c, err)
			}
		})
	}
}

func TestValidate_DAVConnectionContracts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params []string
	}{
		{"email", []string{"imap_host", "smtp_host", "login"}},
		{"caldav", []string{"login"}},
		{"carddav", []string{"login"}},
		{"exchange", []string{"server", "login"}},
		{"webdav", []string{"server", "login"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection := func() *Manifest {
				var params []SettingsParam
				for _, name := range tc.params {
					params = append(params, SettingsParam{Name: name, Type: "string"})
				}
				m := manifestWithSettingsGroup(t, "conn", params, []SettingsSecret{{Name: "password"}})
				m.Tools[0].CapabilitiesRequired = []Capability{{Name: tc.name, Config: map[string]any{"conn_from": "conn"}}}
				return m
			}
			if err := Validate(connection()); err != nil {
				t.Fatalf("complete connection rejected: %v", err)
			}
			for _, mutation := range []struct {
				name, want string
				mutate     func(*Manifest)
			}{
				{"missing reference", "requires conn_from", func(m *Manifest) { m.Tools[0].CapabilitiesRequired[0].Config = nil }},
				{"undeclared group", "not a declared settings group", func(m *Manifest) { m.Settings = nil }},
				{"missing password", `secret "password"`, func(m *Manifest) { m.Settings[0].Secrets = nil }},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					m := connection()
					mutation.mutate(m)
					if err := Validate(m); err == nil || !strings.Contains(err.Error(), mutation.want) {
						t.Fatalf("want error containing %q, got %v", mutation.want, err)
					}
				})
			}
			for index, name := range tc.params {
				t.Run("missing "+name, func(t *testing.T) {
					m := connection()
					m.Settings[0].Params = append(m.Settings[0].Params[:index], m.Settings[0].Params[index+1:]...)
					if err := Validate(m); err == nil || !strings.Contains(err.Error(), `param "`+name+`"`) {
						t.Fatalf("want missing %s error, got %v", name, err)
					}
				})
			}
		})
	}
}

func TestValidate_AcceptsWebhookInboxCapability(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "webhook_inbox"}}
	if err := Validate(m); err != nil {
		t.Fatalf("capability webhook_inbox must be valid, got: %v", err)
	}
}

func TestValidate_WebhookInboxRejectsConfig(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{
		Name:   "webhook_inbox",
		Config: map[string]any{"header_name": "X-Unsafe-Guest-Choice"},
	}}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "webhook_inbox") {
		t.Fatalf("webhook_inbox config must be rejected and identified: %v", err)
	}
}

func TestValidate_AcceptsLLMAndReservedCaps(t *testing.T) {
	for _, name := range []string{"llm", "progress", "sleep"} {
		m := validFixture()
		m.Tools[0].CapabilitiesRequired = []Capability{{Name: name}}
		if err := Validate(m); err != nil {
			t.Fatalf("capability %q must be valid, got: %v", name, err)
		}
	}
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "iskra.llm.chat"}}
	if err := Validate(m); err == nil {
		t.Fatal("iskra.* namespace must be rejected after retire")
	}
}

func TestValidate_RequestInputCapability(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "request_input"}}
	m.Runtime.Quotas.InteractionTimeoutS = 300
	if err := Validate(m); err != nil {
		t.Fatalf("request_input + interaction_timeout_s should be valid: %v", err)
	}
}

func TestValidate_RequestInputRequiresInteractionTimeout(t *testing.T) {
	m := validFixture()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "request_input"}}
	m.Runtime.Quotas.InteractionTimeoutS = 0 // not set
	if err := Validate(m); err == nil {
		t.Fatal("request_input without interaction_timeout_s must fail validation")
	}
}

func TestValidate_RequestInputRejectsContainerRuntime(t *testing.T) {
	m := validFixture()
	m.Source.Language = "oci-image"
	m.Source.OCIImage = "registry.example/interactive:1"
	m.Source.OCIDigest = "sha256:" + strings.Repeat("a", 64)
	m.Runtime.Kind = "container-long-running"
	idle := 300
	m.Runtime.IdleTimeoutS = &idle
	m.Runtime.Quotas.InteractionTimeoutS = 300
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "request_input"}}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "request_input") {
		t.Fatalf("container request_input must fail with a precise error, got %v", err)
	}
}

// A call quota above StandardTimeoutS is admitted only for a wasm-per-call
// manifest without request_input and without an interaction budget; every
// other runtime kind, including the non-executing prompt runtime, keeps the
// standard ceiling.
func TestValidate_ExtendedTimeoutOnlyForNonInteractiveWasm(t *testing.T) {
	interactive := func(m *Manifest) {
		m.Tools[0].CapabilitiesRequired = []Capability{{Name: "request_input"}}
		m.Runtime.Quotas.InteractionTimeoutS = 60
	}
	interactionBudget := func(m *Manifest) { m.Runtime.Quotas.InteractionTimeoutS = 60 }
	container := func(m *Manifest) {
		m.Source.Language = "oci-image"
		m.Source.OCIImage = "registry.example/long:1"
		m.Source.OCIDigest = "sha256:" + strings.Repeat("a", 64)
		m.Runtime.Kind = "container-long-running"
		idle := 300
		m.Runtime.IdleTimeoutS = &idle
	}
	prompt := func(m *Manifest) { *m = *validMarkdownManifest() }
	cases := []struct {
		name     string
		mut      func(*Manifest)
		timeoutS int
		wantErr  string
	}{
		{"request_input above the standard ceiling", interactive, 301, "timeout_s"},
		{"request_input at the standard ceiling", interactive, 300, ""},
		{"interaction budget above the standard ceiling", interactionBudget, 301, "timeout_s"},
		{"container above the standard ceiling", container, 301, "timeout_s"},
		{"container at the standard ceiling", container, 300, ""},
		{"prompt may exceed the executing standard ceiling", prompt, 301, ""},
		{"non-interactive wasm at the hub cap", func(*Manifest) {}, 1800, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := validFixture()
			c.mut(m)
			m.Runtime.Quotas.TimeoutS = c.timeoutS
			err := Validate(m)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("want error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}

func validMarkdownManifest() *Manifest {
	return &Manifest{
		SchemaVersion: 1,
		Bundle:        "p.uuid.refund",
		Version:       "1.0.0",
		Source:        Source{Language: "markdown"},
		Runtime:       Runtime{Kind: "prompt"},
		Tools:         []Tool{{ID: "refund_proc", Description: "when a refund is requested", BodyFile: "refund.md"}},
		ACL:           ACL{ExposureScope: "principal", PrincipalID: "uuid"},
	}
}

func TestValidate_Markdown_OK(t *testing.T) {
	if err := Validate(validMarkdownManifest()); err != nil {
		t.Fatalf("valid markdown manifest rejected: %v", err)
	}
}

func TestValidate_Markdown_RequiresBodyFile(t *testing.T) {
	m := validMarkdownManifest()
	m.Tools[0].BodyFile = ""
	if err := Validate(m); err == nil {
		t.Fatal("expected error for markdown tool without body_file")
	}
}

func TestValidate_Markdown_BodyFileMustBeMD(t *testing.T) {
	m := validMarkdownManifest()
	m.Tools[0].BodyFile = "refund.txt"
	if err := Validate(m); err == nil {
		t.Fatal("expected error for non-.md body_file")
	}
}

func TestValidate_Markdown_RejectsCapabilities(t *testing.T) {
	m := validMarkdownManifest()
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "http", Config: map[string]any{"allow_hosts": []any{"example.com"}}}}
	if err := Validate(m); err == nil {
		t.Fatal("expected error: markdown tools cannot declare capabilities")
	}
}

func TestValidate_Markdown_RejectsSecrets(t *testing.T) {
	m := validMarkdownManifest()
	m.Secrets = []Secret{{Slot: "token", Scope: "account"}}
	if err := Validate(m); err == nil {
		t.Fatal("expected error: markdown bundles cannot declare secrets")
	}
}

func TestValidate_Markdown_RejectsWrongRuntime(t *testing.T) {
	m := validMarkdownManifest()
	m.Runtime.Kind = "wasm-per-call"
	m.Runtime.Quotas = Quotas{TimeoutS: 30, MemoryMB: 64, CPUMs: 1000}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "markdown requires runtime.kind prompt") {
		t.Fatalf("expected consistency error: markdown requires runtime.kind prompt, got %v", err)
	}
}

func TestValidate_HTTPViaVPN_OK(t *testing.T) {
	m := validVPNManifest()
	if err := Validate(&m); err != nil {
		t.Fatalf("expected valid via_vpn manifest, got %v", err)
	}
}

func TestValidate_HTTPViaVPN_RejectsBothAllowHostsAndViaVPN(t *testing.T) {
	m := validVPNManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["allow_hosts"] = []any{"a.example"}
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: allow_hosts and via_vpn are mutually exclusive")
	}
}

func TestValidate_HTTPViaVPN_RequiresVPNSlotRef(t *testing.T) {
	m := validVPNManifest()
	delete(m.Tools[0].CapabilitiesRequired[0].Config, "vpn_slot")
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: via_vpn requires vpn_slot")
	}
}

func TestValidate_HTTPViaVPN_SlotMustBeDeclared(t *testing.T) {
	m := validVPNManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["vpn_slot"] = "not_declared"
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: vpn_slot must reference a declared secret")
	}
}

func TestValidate_HTTPViaVPN_SlotMustUseVPNPrefix(t *testing.T) {
	m := validVPNManifest()
	if err := Validate(&m); err != nil {
		t.Fatalf("valid VPN basis rejected: %v", err)
	}
	m.Secrets[0].Slot = "connection"
	m.Tools[0].CapabilitiesRequired[0].Config["vpn_slot"] = "connection"
	if err := Validate(&m); err == nil {
		t.Fatal("declared ordinary secret must not be used as a VPN slot")
	}
}

func TestValidate_HTTPViaVPN_SlotScopeAccountRejected(t *testing.T) {
	m := validVPNManifest()
	m.Secrets[0].Scope = "account"
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: vpn slot scope account is not allowed (accountID absent from claims)")
	}
}

// Пустой scope разрешён обычному слоту, но VPN требует явную область.
func TestValidate_HTTPViaVPN_SlotScopeEmptyRejected(t *testing.T) {
	m := validVPNManifest()
	m.Secrets[0].Scope = ""
	err := Validate(&m)
	if err == nil {
		t.Fatal("expected rejection: vpn slot with empty scope is not allowed (want profile|org|system)")
	}
	if !strings.Contains(err.Error(), "scope") || !strings.Contains(err.Error(), "vpn_config") {
		t.Fatalf("expected VPN scope diagnostic, got %v", err)
	}
}

func TestValidate_HTTPPlainAllowHostsStillOK(t *testing.T) {
	m := validVPNManifest()
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"allow_hosts": []any{"gmail.googleapis.com"}}
	m.Secrets = nil
	if err := Validate(&m); err != nil {
		t.Fatalf("plain allow_hosts http must stay valid, got %v", err)
	}
}

// validVPNManifest — минимальный валидный манифест с via_vpn tool + vpn_config слот.
func validVPNManifest() Manifest {
	return Manifest{
		SchemaVersion: 1, Bundle: "vpn-skill", Version: "1.0.0",
		Source:  Source{Language: "go-tinygo", Toolchain: "tinygo-0.41.1"},
		Runtime: Runtime{Kind: "wasm-per-call", Quotas: Quotas{TimeoutS: 90, MemoryMB: 128, CPUMs: 5000}},
		ACL:     ACL{ExposureScope: "instance"},
		Secrets: []Secret{{Slot: "vpn_config", Scope: "profile", Required: true}},
		Tools: []Tool{{ID: "check", CapabilitiesRequired: []Capability{
			{Name: "http", Config: map[string]any{"via_vpn": true, "vpn_slot": "vpn_config"}},
		}}},
	}
}

func TestValidate_HTTPHostsFromSecrets_OK(t *testing.T) {
	m := validHostsFromSecretsManifest()
	if err := Validate(&m); err != nil {
		t.Fatalf("expected valid hosts_from_secrets manifest, got %v", err)
	}
}

func TestValidate_HTTPHostsFromSecrets_MutuallyExclusiveWithAllowHosts(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["allow_hosts"] = []any{"a.example"}
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: allow_hosts and hosts_from_secrets are mutually exclusive")
	}
}

func TestValidate_HTTPHostsFromSecrets_MutuallyExclusiveWithViaVPN(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Secrets = append(m.Secrets, Secret{Slot: "vpn_x", Scope: "org", Required: true})
	m.Tools[0].CapabilitiesRequired[0].Config["via_vpn"] = true
	m.Tools[0].CapabilitiesRequired[0].Config["vpn_slot"] = "vpn_x"
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: via_vpn and hosts_from_secrets are mutually exclusive")
	}
}

func TestValidate_HTTPHostsFromSecrets_EmptyListRejected(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["hosts_from_secrets"] = []any{}
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: hosts_from_secrets must be non-empty")
	}
}

func TestValidate_HTTPHostsFromSecrets_UndeclaredSlotRejected(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["hosts_from_secrets"] = []any{"nope"}
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: slot must be declared in manifest.secrets")
	}
}

func TestValidate_HTTPHostsFromSecrets_MutuallyExclusiveWithHostSuffixes(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["allow_host_suffixes"] = []any{"example.com"}
	if err := Validate(&m); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("expected mutually exclusive hosts_from_secrets rejection, got %v", err)
	}
}

func TestValidate_HTTPHostsFromSecrets_ReservedPrefixRejected(t *testing.T) {
	// The prefix check is case-insensitive; both vpn_ and oauth_ are reserved.
	for _, slot := range []string{"vpn_conn", "oauth_x", "VPN_conn"} {
		t.Run(slot, func(t *testing.T) {
			m := validHostsFromSecretsManifest()
			m.Secrets = append(m.Secrets, Secret{Slot: slot, Scope: "org", Required: true})
			m.Tools[0].CapabilitiesRequired[0].Config["hosts_from_secrets"] = []any{slot}
			if err := Validate(&m); err == nil {
				t.Fatal("expected rejection: reserved vpn_/oauth_ slots cannot feed the egress allowlist")
			}
		})
	}
}

func TestValidate_HTTPHostsFromSecrets_ForwardIdentityRejected(t *testing.T) {
	m := validHostsFromSecretsManifest()
	m.Tools[0].CapabilitiesRequired[0].Config["forward_identity"] = true
	if err := Validate(&m); err == nil {
		t.Fatal("expected rejection: identity headers must not go to a user-chosen host")
	}
}

// allow_host_suffixes: dot-boundary domain suffixes for per-account SaaS hosts
// (design docs/superpowers/specs/2026-07-15-amocrm-skill-design.md).
func TestValidateHTTPAllowHostSuffixes(t *testing.T) {
	base := func(cfg map[string]any) *Manifest {
		m := validFixture()
		m.Tools[0].CapabilitiesRequired = []Capability{{Name: "http", Config: cfg}}
		return m
	}

	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"amocrm.ru"}})); err != nil {
		t.Fatalf("suffixes-only must be valid: %v", err)
	}
	if err := Validate(base(map[string]any{
		"allow_hosts":         []any{"api.example.com"},
		"allow_host_suffixes": []any{"amocrm.ru"},
	})); err != nil {
		t.Fatalf("hosts+suffixes must combine: %v", err)
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{}})); err == nil {
		t.Fatal("empty suffixes with no hosts must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"ru"}})); err == nil {
		t.Fatal("single-label suffix must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"*.amocrm.ru"}})); err == nil {
		t.Fatal("wildcard characters must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{".amocrm.ru"}})); err == nil {
		t.Fatal("leading dot must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"AmoCRM.ru"}})); err == nil {
		t.Fatal("non-lowercase suffix must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"аmocrm.ru"}})); err == nil {
		t.Fatal("non-ASCII (homoglyph) suffix must be rejected")
	}
	if err := Validate(base(map[string]any{"allow_host_suffixes": []any{"amo	crm.ru"}})); err == nil {
		t.Fatal("control characters in suffix must be rejected")
	}
	vpn := base(map[string]any{"via_vpn": true, "vpn_slot": "vpn_x"})
	vpn.Secrets = []Secret{{Slot: "vpn_x", Scope: "profile", Required: true}}
	if err := Validate(vpn); err != nil {
		t.Fatalf("valid VPN basis rejected: %v", err)
	}
	vpn.Tools[0].CapabilitiesRequired[0].Config["allow_host_suffixes"] = []any{"amocrm.ru"}
	if err := Validate(vpn); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("via_vpn and allow_host_suffixes must be mutually exclusive, got %v", err)
	}
}

// validHostsFromSecretsManifest — minimal valid manifest with a
// hosts_from_secrets http tool and two connection slots (BYO endpoint).
func validHostsFromSecretsManifest() Manifest {
	return Manifest{
		SchemaVersion: 1, Bundle: "byo-endpoint", Version: "1.0.0",
		Source:  Source{Language: "go-tinygo", Toolchain: "tinygo-0.41.1"},
		Runtime: Runtime{Kind: "wasm-per-call", Quotas: Quotas{TimeoutS: 90, MemoryMB: 128, CPUMs: 5000}},
		ACL:     ACL{ExposureScope: "instance"},
		Secrets: []Secret{
			{Slot: "conn", Scope: "profile", Required: false},
			{Slot: "conn_org", Scope: "org", Required: false},
		},
		Tools: []Tool{{ID: "read", CapabilitiesRequired: []Capability{
			{Name: "http", Config: map[string]any{"hosts_from_secrets": []any{"conn", "conn_org"}}},
		}}},
	}
}

func TestValidate_SecretScopeVocabulary(t *testing.T) {
	cases := []struct {
		name    string
		scope   string
		wantSub string // "" = valid
	}{
		{"empty is allowed (platform derives)", "", ""},
		{"account", "account", ""},
		{"profile", "profile", ""},
		{"org", "org", ""},
		{"system", "system", ""},
		{"installation", "installation", ""},
		{"acl word user", "user", "user"},
		{"acl word tenant", "tenant", "tenant"},
		{"acl word principal", "principal", "principal"},
		{"opaque garbage", "openweathermap", "openweathermap"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validFixture()
			m.Secrets = []Secret{{Slot: "api_key", Scope: tc.scope}}
			err := Validate(m)
			if tc.wantSub == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "scope") || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("want error containing %q, got %v", tc.wantSub, err)
			}
		})
	}
}

func TestValidate_EmailCapability(t *testing.T) {
	base := func(settings, capCfg string) string {
		return `schema_version: 1
bundle: m1
version: "1.0.0"
author: "A <a@b>"
description: "d"
license: "MIT"
source: { language: go-tinygo, toolchain: tinygo-0.41.1 }
runtime: { kind: wasm-per-call, quotas: { timeout_s: 30, memory_mb: 64, cpu_ms: 1000 } }
acl: { exposure_scope: instance }
` + settings + `
tools:
  - id: t1
    description: "d"
    input_schema: { type: object, properties: {} }
    capabilities_required:
      - { name: log }
      - name: email
        ` + capCfg + `
`
	}
	goodSettings := `settings:
  - group: mail
    title: "Почта"
    scopes: [profile]
    required: true
    params:
      - { name: imap_host, type: string, required: true, title: "IMAP" }
      - { name: smtp_host, type: string, required: true, title: "SMTP" }
      - { name: login, type: string, required: true, title: "Логин" }
    secrets:
      - { name: password, required: true, title: "Пароль" }`

	cases := []struct {
		name, settings, capCfg, wantErr string
	}{
		{"ok", goodSettings, `config: { conn_from: mail }`, ""},
		{"no config", goodSettings, ``, "conn_from"},
		{"unknown group", goodSettings, `config: { conn_from: nope }`, "nope"},
		{"missing param", strings.Replace(goodSettings, "- { name: smtp_host, type: string, required: true, title: \"SMTP\" }\n      ", "", 1), `config: { conn_from: mail }`, "smtp_host"},
		{"missing secret", strings.Replace(goodSettings, "    secrets:\n      - { name: password, required: true, title: \"Пароль\" }", "", 1), `config: { conn_from: mail }`, "password"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m Manifest
			if err := yaml.Unmarshal([]byte(base(tc.settings, tc.capCfg)), &m); err != nil {
				t.Fatalf("yaml: %v", err)
			}
			err := Validate(&m)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

// minimalManifest returns a minimal valid manifest with a single tool ("t1")
// and no settings/capabilities declared yet — callers set
// Tools[0].CapabilitiesRequired to exercise a specific rule.
func minimalManifest(t *testing.T) *Manifest {
	t.Helper()
	return &Manifest{
		SchemaVersion: 1,
		Bundle:        "m1",
		Version:       "1.0.0",
		Author:        "A <a@b>",
		Description:   "d",
		License:       "MIT",
		Source: Source{
			Language:  "go-tinygo",
			Toolchain: "tinygo-0.41.1",
		},
		Runtime: Runtime{
			Kind:   "wasm-per-call",
			Quotas: Quotas{TimeoutS: 30, MemoryMB: 64, CPUMs: 1000},
		},
		Tools: []Tool{{
			ID:          "t1",
			Description: "d",
			InputSchema: map[string]any{"type": "object"},
		}},
		ACL: ACL{ExposureScope: "instance"},
	}
}

// manifestWithSettingsGroup returns minimalManifest with one settings group
// (scope profile) carrying the given params and secrets. Callers set
// Tools[0].CapabilitiesRequired to reference the group via conn_from.
func manifestWithSettingsGroup(t *testing.T, group string, params []SettingsParam, secrets []SettingsSecret) *Manifest {
	t.Helper()
	m := minimalManifest(t)
	m.Settings = []SettingsGroup{{
		Group:   group,
		Title:   group,
		Scopes:  []string{"profile"},
		Params:  params,
		Secrets: secrets,
	}}
	return m
}

// TestCaldavConnFromValid: tool declares caldav with conn_from naming a declared
// settings group with login param + password secret -> manifest passes.
func TestCaldavConnFromValid(t *testing.T) {
	m := manifestWithSettingsGroup(t, "calendar_conn",
		[]SettingsParam{{Name: "login", Type: "string", Required: true}, {Name: "server", Type: "string"}},
		[]SettingsSecret{{Name: "password", Required: true}})
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "caldav", Config: map[string]any{"conn_from": "calendar_conn"}}}
	if err := Validate(m); err != nil {
		t.Fatalf("valid caldav manifest rejected: %v", err)
	}
}

// TestCaldavConnFromUndeclaredGroup: conn_from names a missing group -> error.
func TestCaldavConnFromUndeclaredGroup(t *testing.T) {
	m := minimalManifest(t)
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "caldav", Config: map[string]any{"conn_from": "nope"}}}
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "conn_from") {
		t.Fatalf("want conn_from error, got %v", err)
	}
}

// TestCaldavConnFromMissing: caldav without conn_from config -> error.
func TestCaldavConnFromMissing(t *testing.T) {
	m := minimalManifest(t)
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "caldav"}}
	err := Validate(m)
	if err == nil || !strings.Contains(err.Error(), "conn_from") {
		t.Fatalf("want conn_from error, got %v", err)
	}
}

// TestCaldavOptionalParamTypes: server and work_hours must be type string
// when the conn group declares them; timezone may be EITHER string or enum —
// the caldav skill manifest (Task 15) declares timezone as enum, so the
// validator must not be stricter than that shape. Any other type is rejected
// and the error names the offending param.
func TestCaldavOptionalParamTypes(t *testing.T) {
	build := func(extra SettingsParam) *Manifest {
		m := manifestWithSettingsGroup(t, "calendar_conn",
			[]SettingsParam{{Name: "login", Type: "string", Required: true}, extra},
			[]SettingsSecret{{Name: "password", Required: true}})
		m.Tools[0].CapabilitiesRequired = []Capability{{Name: "caldav", Config: map[string]any{"conn_from": "calendar_conn"}}}
		return m
	}
	cases := []struct {
		name    string
		param   SettingsParam
		wantErr bool
	}{
		{"server string ok", SettingsParam{Name: "server", Type: "string"}, false},
		{"server boolean rejected", SettingsParam{Name: "server", Type: "boolean"}, true},
		{"timezone enum ok", SettingsParam{Name: "timezone", Type: "enum", Enum: []string{"Europe/Moscow"}}, false},
		{"timezone string ok", SettingsParam{Name: "timezone", Type: "string"}, false},
		{"timezone number rejected", SettingsParam{Name: "timezone", Type: "number"}, true},
		{"work_hours string ok", SettingsParam{Name: "work_hours", Type: "string"}, false},
		{"work_hours boolean rejected", SettingsParam{Name: "work_hours", Type: "boolean"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(build(tc.param))
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.param.Name) {
					t.Fatalf("want error naming %q, got %v", tc.param.Name, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// TestExchangeConnFromValid: tool declares exchange with conn_from naming a
// declared settings group with server+login params + password secret ->
// manifest passes. exchange mirrors caldav's conn_from indirection (ADR-109);
// the group param is named "server", not "ews_url", because resolveDavConn
// (dav.go:123) reads that name — the shared resolver Task 3 reuses instead of
// a copy of email.go's own resolver.
func TestExchangeConnFromValid(t *testing.T) {
	m := manifestWithSettingsGroup(t, "exchange",
		[]SettingsParam{{Name: "server", Type: "string", Required: true},
			{Name: "login", Type: "string", Required: true}},
		[]SettingsSecret{{Name: "password", Required: true}})
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "exchange", Config: map[string]any{"conn_from": "exchange"}}}
	if err := Validate(m); err != nil {
		t.Fatalf("valid exchange manifest rejected: %v", err)
	}
}

// TestExchangeConnFromMissing: exchange without conn_from config -> error.
func TestExchangeConnFromMissing(t *testing.T) {
	m := minimalManifest(t)
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "exchange"}}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "conn_from") {
		t.Fatalf("want conn_from error, got %v", err)
	}
}

// TestExchangeConnFromUndeclaredGroup: conn_from names a missing group -> error.
func TestExchangeConnFromUndeclaredGroup(t *testing.T) {
	m := minimalManifest(t)
	m.Tools[0].CapabilitiesRequired = []Capability{{Name: "exchange", Config: map[string]any{"conn_from": "nope"}}}
	if err := Validate(m); err == nil || !strings.Contains(err.Error(), "conn_from") {
		t.Fatalf("want undeclared-group error, got %v", err)
	}
}

// TestDAVBundleForbidsSettingsAndSecret: a bundle where ANY tool declares
// email/caldav/exchange/carddav/webdav must not declare settings or secret in
// ANY tool — otherwise the guest could read the decrypted connection password
// and the "credentials never reach the guest" thesis dies. Both directions
// covered.
func TestDAVBundleForbidsSettingsAndSecret(t *testing.T) {
	for _, davCap := range []string{"email", "caldav", "exchange", "carddav", "webdav"} {
		for _, banned := range []string{"settings", "secret"} {
			// Each conn group is complete for its capability (email additionally
			// needs imap_host/smtp_host; exchange needs server) so the
			// settings/secret ban is the ONLY violation in the manifest — the
			// test must not pass for the wrong reason (an incomplete conn group
			// would also error).
			params := []SettingsParam{{Name: "login", Type: "string", Required: true}}
			switch davCap {
			case "email":
				params = []SettingsParam{
					{Name: "imap_host", Type: "string", Required: true},
					{Name: "smtp_host", Type: "string", Required: true},
					{Name: "login", Type: "string", Required: true},
				}
			case "exchange", "webdav":
				params = []SettingsParam{
					{Name: "server", Type: "string", Required: true},
					{Name: "login", Type: "string", Required: true},
				}
			}
			m := manifestWithSettingsGroup(t, "conn", params,
				[]SettingsSecret{{Name: "password", Required: true}})
			m.Tools[0].CapabilitiesRequired = []Capability{{Name: davCap, Config: map[string]any{"conn_from": "conn"}}}
			if err := Validate(m); err != nil {
				t.Fatalf("%s admissible connection basis rejected: %v", davCap, err)
			}
			m.Tools = append(m.Tools, Tool{ID: "other", CapabilitiesRequired: []Capability{{Name: banned}}})
			err := Validate(m)
			if err == nil || !strings.Contains(err.Error(), banned) {
				t.Fatalf("%s+%s: want ban error, got %v", davCap, banned, err)
			}
			if !strings.Contains(err.Error(), "other") {
				t.Fatalf("%s+%s: want ban error naming the offending tool, got %v", davCap, banned, err)
			}
		}
	}
}

// TestRepeatableInstanceSlotLength — у repeatable-группы слот экземпляра длиннее
// на `__<16 hex>`, и валидатор обязан мерить именно его: иначе манифест
// публикуется, а создание каждого аккаунта падает на пределе в 64 символа
// (находка code-review, issue #1848).
func TestRepeatableInstanceSlotLength(t *testing.T) {
	long := "conn_" + strings.Repeat("x", 45)
	m := minimalManifest(t)
	m.Settings = []SettingsGroup{{
		Group: long, Scopes: []string{"profile"},
		Params:  []SettingsParam{{Name: "login", Type: "string", Required: true}},
		Secrets: []SettingsSecret{{Name: "password", Required: true}},
	}}
	if err := Validate(m); err != nil {
		t.Fatalf("ordinary group with a valid short slot rejected: %v", err)
	}
	m.Settings[0].Repeatable = &SettingsRepeatable{MaxInstances: 10, LabelFrom: "login"}
	if err := Validate(m); err == nil {
		t.Fatal("repeatable instance slot longer than 64 chars must be rejected")
	}
	m.Settings[0].Group = "mail"
	if err := Validate(m); err != nil {
		t.Fatalf("short repeatable group rejected: %v", err)
	}
}

// TestRepeatableSecretNameUnderscore — SDK-валидатор обязан отвергать имя
// секрета repeatable-группы с ведущим подчёркиванием так же, как серверный:
// иначе автор получает отказ только при публикации манифеста, который
// поставляемый SDK объявил валидным (issue #1848).
func TestRepeatableSecretNameUnderscore(t *testing.T) {
	base := func() *Manifest {
		m := minimalManifest(t)
		m.Settings = []SettingsGroup{{
			Group: "mail", Scopes: []string{"profile"},
			Repeatable: &SettingsRepeatable{MaxInstances: 10, LabelFrom: "login"},
			Params:     []SettingsParam{{Name: "login", Type: "string", Required: true}},
		}}
		return m
	}
	m := base()
	m.Settings[0].Secrets = []SettingsSecret{{Name: "token"}}
	if err := Validate(m); err != nil {
		t.Fatalf("ordinary secret name rejected: %v", err)
	}
	for _, name := range []string{"_token", "_0123456789abcdef_token"} {
		m := base()
		m.Settings[0].Secrets = []SettingsSecret{{Name: name}}
		if err := Validate(m); err == nil {
			t.Fatalf("repeatable secret name %q must reject a leading underscore", name)
		}
	}
}

// TestSettingsGroupNamespaceOverlap — SDK-валидатор так же запрещает
// пересечение пространств слотов групп: `mail` владеет `mail_<secret>`, и
// вторая группа `mail_archive` заняла бы `mail_archive_token`, неотличимый от
// секрета `archive_token` самой `mail` (issue #1848).
func TestSettingsGroupNamespaceOverlap(t *testing.T) {
	m := minimalManifest(t)
	m.Settings = []SettingsGroup{
		{
			Group: "mail", Scopes: []string{"profile"},
			Repeatable: &SettingsRepeatable{MaxInstances: 3, LabelFrom: "login"},
			Params:     []SettingsParam{{Name: "login", Type: "string", Required: true}},
		},
		{Group: "archive", Scopes: []string{"profile"}, Params: []SettingsParam{{Name: "path", Type: "string", Required: true}}},
	}
	if err := Validate(m); err != nil {
		t.Fatalf("independent group names rejected: %v", err)
	}
	m.Settings[1].Group = "mail_archive"
	if err := Validate(m); err == nil {
		t.Fatal("repeatable group slot namespaces must not overlap")
	}
	m.Settings[0].Repeatable = nil
	if err := Validate(m); err != nil {
		t.Fatalf("ordinary groups may share a name prefix: %v", err)
	}
}

func TestValidate_InteractionTimeoutWithoutRequestInputOK(t *testing.T) {
	m := validFixture()
	m.Runtime.Quotas.InteractionTimeoutS = 300
	// Non-interactive skills may still declare an interaction budget.
	if err := Validate(m); err != nil {
		t.Fatalf("non-interactive skill must not require interaction_timeout_s: %v", err)
	}
}
