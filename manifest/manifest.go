// Package manifest is the public bundle manifest spec (v1). It is the ONLY
// hub package an upstream platform imports; keep it dependency-light and
// stable — the shape is a frozen contract across the open-source split.
package manifest

// CurrentSchemaVersion is the highest manifest schema the hub understands.
const CurrentSchemaVersion = 1

// MaxHTTPCapabilityTimeoutS limits an optional timeout_s on one outbound HTTP
// capability call. A short per-hop deadline leaves the guest time to reconcile
// an uncertain mutation before its full runtime budget expires.
const MaxHTTPCapabilityTimeoutS = 60

// Manifest is a bundle manifest (manifest.yaml v1). See design §5.2.
type Manifest struct {
	SchemaVersion int    `yaml:"schema_version"`
	Bundle        string `yaml:"bundle"`
	Version       string `yaml:"version"`
	Author        string `yaml:"author"`
	// Title is an optional human-readable display name (any language, single
	// line, <=80 runes). Bundle stays the stable machine identifier; platforms
	// show Title in skill pickers when present. The hub stores the value as
	// written; consumers trim surrounding whitespace before use, so a
	// whitespace-only Title equals absent (validation accepts it).
	Title       string   `yaml:"title,omitempty"`
	Description string   `yaml:"description"`
	License     string   `yaml:"license"`
	Source      Source   `yaml:"source"`
	Runtime     Runtime  `yaml:"runtime"`
	Tools       []Tool   `yaml:"tools"`
	ACL         ACL      `yaml:"acl"`
	Secrets     []Secret `yaml:"secrets"`
	// Settings declares settings groups (params + secrets kept together): the
	// platform stores group instances per scope and atomically resolves the
	// effective one (profile overrides org as a whole). A group's secrets live
	// in OpenBao as derived slots <group>_<name>. Optional; coexists with Secrets.
	// See docs/superpowers/specs/2026-07-17-skill-settings-groups-design.md.
	Settings []SettingsGroup `yaml:"settings"`
	// Background declares the bundle's self-paced background execution: the
	// platform runner invokes Tool on a schedule and the tool's JSON result may
	// carry next_run_in_s to set its own next wake-up. Optional.
	Background *Background `yaml:"background"`
	// Launch declares a manual-run entry (§5.1). Optional; coexists with
	// Background — a bundle may be scheduled AND manually launchable.
	Launch *Launch `yaml:"launch,omitempty" json:"launch,omitempty"`
	// Scenarios are author-shipped usage scenarios (playbooks) the platform
	// seeds into its scenario store when the bundle is listed/approved. The
	// two-layer shape mirrors the platform model: name/description face the
	// user, tech_context/steps[].detail feed the agent. Optional.
	Scenarios []Scenario `yaml:"scenarios,omitempty" json:"scenarios,omitempty"`
	// ApprovalModeAvailable declares whether the user may allow this bundle to
	// act without re-confirming every RequestInputKindConfirmation form.
	// Absent means available: a new bundle offers the setting without its
	// author knowing about the field. Set false to withhold the setting for
	// this bundle; the platform admin can override the value per bundle.
	ApprovalModeAvailable *bool `yaml:"approval_mode_available,omitempty" json:"approval_mode_available,omitempty"`
	// LoginErrorCodes names the fault codes this bundle returns when an
	// external service rejected its key or sign-in; the platform shows a
	// "sign-in error" badge for them. A nil pointer means the field is absent
	// and the platform falls back to its default code set; a declared list —
	// even an empty one — replaces that set. Platform capability codes
	// (mcp_unauthorized, oauth_revoked) always count. The pointer keeps
	// "absent" and "empty" apart through YAML and the hub's JSON storage.
	LoginErrorCodes *[]string `yaml:"login_error_codes,omitempty" json:"login_error_codes,omitempty"`
}

// ApprovalModeOffered reports whether the manifest offers the approval-mode
// setting. Absent flag means offered — see ApprovalModeAvailable.
func (m Manifest) ApprovalModeOffered() bool {
	return m.ApprovalModeAvailable == nil || *m.ApprovalModeAvailable
}

// Source describes where the bundle's executable comes from.
type Source struct {
	Language  string `yaml:"language"`   // go-tinygo | oci-image | markdown
	Toolchain string `yaml:"toolchain"`  // required if go-tinygo (part of build cache-key)
	OCIImage  string `yaml:"oci_image"`  // required if oci-image
	OCIDigest string `yaml:"oci_digest"` // required if oci-image; = image config ID (sha256)
}

// Runtime describes how the bundle executes.
type Runtime struct {
	Kind         string `yaml:"kind"`            // wasm-per-call | container-long-running | prompt
	IdleTimeoutS *int   `yaml:"idle_timeout_s"`  // required if container-long-running
	MaxTokenTTLS *int   `yaml:"max_token_ttl_s"` // optional; nil = hub does not bound issuer exp
	Quotas       Quotas `yaml:"quotas"`
}

// Quotas are the per-invoke resource limits.
type Quotas struct {
	TimeoutS            int `yaml:"timeout_s"`             // enforced execution budget; paused during request_input
	MemoryMB            int `yaml:"memory_mb"`             // enforced (WithMemoryLimitPages)
	CPUMs               int `yaml:"cpu_ms"`                // RESERVED in Phase 1 (validator requires the field)
	InteractionTimeoutS int `yaml:"interaction_timeout_s"` // A4 Phase 2: aggregate request_input wait budget; required when request_input is declared
	StoreTotalMB        int `yaml:"store_total_mb"`        // skill-caps Phase 1: per-scope store cap (MB); 0 = unset
	StoreMaxCount       int `yaml:"store_max_count"`       // skill-caps Phase 1: per-scope store object count cap; 0 = unset
}

// Capability is a declared capability requirement of a tool.
type Capability struct {
	Name   string         `yaml:"name"`   // base capability: http|kv|secret|log|now|random|llm|progress
	Config map[string]any `yaml:"config"` // e.g. http: {allow_hosts: [...]}
}

// Tool is a single callable tool exposed by the bundle.
type Tool struct {
	ID                   string         `yaml:"id"`
	Description          string         `yaml:"description"`
	InputSchema          map[string]any `yaml:"input_schema"`
	CapabilitiesRequired []Capability   `yaml:"capabilities_required"`
	// BodyFile names the markdown file (inside source.zip) returned verbatim on
	// tools/call. Required for source.language=markdown; empty otherwise.
	BodyFile string `yaml:"body_file"`
}

// ACL controls who may see/invoke the bundle.
type ACL struct {
	ExposureScope string `yaml:"exposure_scope"`       // instance|tenant|principal|project
	TenantID      string `yaml:"tenant_id"`            // required if scope=tenant
	PrincipalID   string `yaml:"principal_id"`         // required if scope=principal
	ProjectID     string `yaml:"project_id,omitempty"` // required if scope=project; opaque to the hub
}

// Secret declares a secret slot the bundle expects (values are never stored).
type Secret struct {
	Slot        string `yaml:"slot"`
	Description string `yaml:"description"`
	Scope       string `yaml:"scope"` // empty (platform derives) or account|profile|org|system; validated by validateSecretScopes
	Required    bool   `yaml:"required"`
	// Writable, when true, lets a running container-skill write this slot via the
	// runtime secret.put cap (skill-caps Phase 1). Requires explicit per-slot user
	// consent at activation; read-only slots (default) can never be written at runtime.
	Writable bool `yaml:"writable"`
	// Title is an optional settings-form label for the slot (single line,
	// <=80 runes). Without it the platform shows the slot name.
	Title string `yaml:"title,omitempty"`
	// OAuthFallback names a platform OAuth provider ([a-z0-9_]+) this slot
	// stands in for: the slot is a manual fallback needed only when the
	// installation has not configured that provider, and the platform hides
	// it from the settings form otherwise. A reserved oauth_* slot cannot
	// declare it.
	OAuthFallback string `yaml:"oauth_fallback,omitempty"`
}

// Background is the alarm-clock contract (background-skills design §I).
type Background struct {
	Tool      string `yaml:"tool"`       // must reference a declared tool id
	IntervalS int    `yaml:"interval_s"` // default cadence; 60..86400
}

// Launch declares a manual-run entry: the skill gets a persistent chat and a
// "Run" button; prompt is sent into that chat on launch. Queue size for the
// panel comes from a tool literally named "queue_status" when declared.
type Launch struct {
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Prompt      string `yaml:"prompt" json:"prompt"`
}

// Scenario is one author-shipped playbook (see Manifest.Scenarios).
type Scenario struct {
	Name        string         `yaml:"name" json:"name"`
	Description string         `yaml:"description,omitempty" json:"description,omitempty"`
	TechContext string         `yaml:"tech_context,omitempty" json:"tech_context,omitempty"`
	Steps       []ScenarioStep `yaml:"steps" json:"steps"`
}

// ScenarioStep is a single checklist step: Title is user-facing, Detail is
// the agent-facing instruction.
type ScenarioStep struct {
	Title  string `yaml:"title" json:"title"`
	Detail string `yaml:"detail,omitempty" json:"detail,omitempty"`
}

// SettingsGroup is a single bundle settings group (see spec §1).
type SettingsGroup struct {
	Autofill        bool                      `yaml:"autofill,omitempty" json:"autofill,omitempty"`
	AutofillPresets map[string]map[string]any `yaml:"autofill_presets,omitempty" json:"autofill_presets,omitempty"`
	Group           string                    `yaml:"group"`
	Title           string                    `yaml:"title"`
	Scopes          []string                  `yaml:"scopes"` // subset of {profile, org}
	Required        bool                      `yaml:"required"`
	// KnowledgeMap marks this group as the bundle's connection for the
	// knowledge-map feature (at most one group per bundle).
	KnowledgeMap bool `yaml:"knowledge_map"`
	// Repeatable turns the group into a collection of equal instances instead
	// of a singleton (issue #1848): one installed bundle may hold up to
	// MaxInstances connections that differ only by their parameters. Absent
	// declaration keeps the historical single-instance semantics.
	Repeatable *SettingsRepeatable `yaml:"repeatable"`
	Params     []SettingsParam     `yaml:"params"`
	Secrets    []SettingsSecret    `yaml:"secrets"`
}

// SettingsRepeatable declares a settings group as a collection of equal
// instances. MaxInstances bounds one effective collection (a personal
// collection shadows an organization one whole, they are never merged).
// LabelFrom names a required string param of the same group used as the
// human-readable label of an instance; the authoritative discriminator stays
// the instance id. Labels may coincide unless LabelConstraints says otherwise.
type SettingsRepeatable struct {
	MaxInstances     int                       `yaml:"max_instances"`
	LabelFrom        string                    `yaml:"label_from"`
	LabelConstraints *SettingsLabelConstraints `yaml:"label_constraints,omitempty"`
}

// SettingsLabelConstraints optionally normalizes and bounds the label param.
// Lengths count Unicode code points after optional trimming; a zero bound is
// unspecified. Uniqueness applies within one profile or organization collection.
// Omitting the declaration preserves the historical label behavior.
type SettingsLabelConstraints struct {
	TrimSpace             bool `yaml:"trim_space"`
	MinLength             int  `yaml:"min_length"`
	MaxLength             int  `yaml:"max_length"`
	UniqueCaseInsensitive bool `yaml:"unique_case_insensitive"`
}

// SettingsParam is a non-secret typed parameter of a settings group.
type SettingsParam struct {
	Name        string   `yaml:"name"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Type        string   `yaml:"type"` // string|number|boolean|enum
	Required    bool     `yaml:"required"`
	Default     any      `yaml:"default"` // mutually exclusive with required
	Enum        []string `yaml:"enum"`    // only valid for type=enum
}

// SettingsSecret is a settings group secret; stored as a derived slot <group>_<name>.
type SettingsSecret struct {
	Name        string `yaml:"name"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Required    bool   `yaml:"required"`
}
