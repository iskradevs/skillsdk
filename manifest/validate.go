package manifest

import (
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// Authoring limits shared by pre-publish validation and source builders.
const (
	MaxToolIDBytes       = 64
	MaxResourceFileBytes = 64 << 10
)

// SourceFileKind identifies whether a source archive entry is compiler input,
// module metadata, or a resource consumed by the skill at runtime.
type SourceFileKind string

const (
	SourceFileCompiler SourceFileKind = "compiler"
	SourceFileModule   SourceFileKind = "module"
	SourceFileResource SourceFileKind = "resource"
)

// LimitViolation reports a structured authoring-limit failure.
type LimitViolation struct {
	Kind    string
	Subject string
	Limit   int
	Actual  int
}

func (e *LimitViolation) Error() string {
	switch e.Kind {
	case "tool_name_length":
		return fmt.Sprintf("manifest: tool id %q exceeds %d bytes (actual %d)", e.Subject, e.Limit, e.Actual)
	case "resource_file_size":
		return fmt.Sprintf("manifest: resource file %q exceeds %d bytes (actual %d)", e.Subject, e.Limit, e.Actual)
	default:
		return fmt.Sprintf("manifest: %s %q exceeds limit %d (actual %d)", e.Kind, e.Subject, e.Limit, e.Actual)
	}
}

// ErrorDetails returns stable fields suitable for API error envelopes.
func (e *LimitViolation) ErrorDetails() map[string]any {
	details := map[string]any{
		"kind":   e.Kind,
		"limit":  e.Limit,
		"actual": e.Actual,
	}
	if e.Kind == "tool_name_length" {
		details["tool"] = e.Subject
	} else if e.Kind == "resource_file_size" {
		details["file"] = e.Subject
	}
	return details
}

// classifySourceFile applies the closed source archive classification. Unknown
// file types are resources so new extensions cannot bypass resource limits.
// The root vendor subtree is compiler input as a whole: TinyGo, rather than a
// parallel extension allowlist here, decides which vendored files it consumes.
func classifySourceFile(name string) SourceFileKind {
	if path.Ext(name) == ".go" || strings.HasPrefix(name, "vendor/") {
		return SourceFileCompiler
	}
	if name == "go.mod" || name == "go.sum" {
		return SourceFileModule
	}
	return SourceFileResource
}

// ValidateSourceArchiveEntryName accepts only canonical slash paths and keeps
// the archive directory bit consistent with the trailing-slash spelling.
func ValidateSourceArchiveEntryName(name string, isDir bool) error {
	hasDirSuffix := strings.HasSuffix(name, "/")
	if hasDirSuffix != isDir {
		return fmt.Errorf("source archive entry %q directory mode does not match its name", name)
	}
	trimmed := name
	if isDir {
		trimmed = strings.TrimSuffix(name, "/")
	}
	if trimmed == "" || trimmed == "." {
		return fmt.Errorf("source archive entry %q must identify a relative path", name)
	}
	if strings.ContainsRune(trimmed, 0) {
		return fmt.Errorf("source archive entry %q contains NUL", name)
	}
	if strings.Contains(trimmed, `\`) {
		return fmt.Errorf("source archive entry %q contains a backslash", name)
	}
	if !fs.ValidPath(trimmed) {
		return fmt.Errorf("source archive entry %q is not a canonical slash path", name)
	}
	return nil
}

// ValidateSourceFile composes canonical archive naming, source classification,
// and the local resource size policy. Compiler inputs remain subject to the
// authoritative TinyGo build in the remote prepublish pipeline.
func ValidateSourceFile(name string, size int) (SourceFileKind, error) {
	if err := ValidateSourceArchiveEntryName(name, false); err != nil {
		return "", err
	}
	kind := classifySourceFile(name)
	if kind == SourceFileResource && size > MaxResourceFileBytes {
		return "", &LimitViolation{
			Kind:    "resource_file_size",
			Subject: name,
			Limit:   MaxResourceFileBytes,
			Actual:  size,
		}
	}
	return kind, nil
}

// ValidateForPublish composes general manifest validation with the constraints
// that apply only when authoring a new version (tool id length, top-level
// secret slot grammar and uniqueness). Runtime readers keep using Validate so
// already-stored manifests remain readable, rebuildable and repairable through
// a new version. The slot pass runs first: cross-field checks in Validate (the
// MCP bearer binding) also react to a duplicated slot, but only this pass names
// the offending fields.
func ValidateForPublish(m *Manifest) error {
	if err := validatePublishSecretSlots(m.Secrets); err != nil {
		return err
	}
	if err := Validate(m); err != nil {
		return err
	}
	for _, tool := range m.Tools {
		if len(tool.ID) > MaxToolIDBytes {
			return &LimitViolation{
				Kind:    "tool_name_length",
				Subject: tool.ID,
				Limit:   MaxToolIDBytes,
				Actual:  len(tool.ID),
			}
		}
	}
	return nil
}

// Secret-slot publication rules reported by SecretSlotViolation.
const (
	SecretSlotRuleGrammar   = "grammar"
	SecretSlotRuleDuplicate = "duplicate"
)

// SecretSlotViolation is the first top-level secret slot a newly published
// manifest may not carry. Index addresses secrets[Index].slot; for a duplicate,
// First addresses the earlier declaration that already claimed the name.
type SecretSlotViolation struct {
	Index int
	Slot  string
	Rule  string
	First int
}

// Field is the manifest path of the offending slot.
func (e *SecretSlotViolation) Field() string { return secretSlotField(e.Index) }

func (e *SecretSlotViolation) Error() string {
	if e.Rule == SecretSlotRuleDuplicate {
		return fmt.Sprintf("manifest: %s %q duplicates %s (secret slots must be unique)", e.Field(), e.Slot, secretSlotField(e.First))
	}
	return fmt.Sprintf("manifest: %s %q must match %s", e.Field(), e.Slot, settingsNameRe.String())
}

// ErrorDetails exposes only manifest paths and the rule — never the
// author-supplied value — so callers may forward it as public error params.
func (e *SecretSlotViolation) ErrorDetails() map[string]any {
	details := map[string]any{"field": e.Field(), "rule": e.Rule}
	if e.Rule == SecretSlotRuleDuplicate {
		details["first"] = secretSlotField(e.First)
	}
	return details
}

func secretSlotField(index int) string { return fmt.Sprintf("secrets[%d].slot", index) }

// validatePublishSecretSlots walks top-level secrets in declaration order and
// rejects the first slot outside the grammar or already declared. Publish-only:
// Validate keeps accepting stored snapshots with such slots so they stay
// readable and repairable through a new version.
func validatePublishSecretSlots(secrets []Secret) error {
	first := make(map[string]int, len(secrets))
	for i, s := range secrets {
		if !IsValidSecretSlotName(s.Slot) {
			return &SecretSlotViolation{Index: i, Slot: s.Slot, Rule: SecretSlotRuleGrammar}
		}
		if j, dup := first[s.Slot]; dup {
			return &SecretSlotViolation{Index: i, Slot: s.Slot, Rule: SecretSlotRuleDuplicate, First: j}
		}
		first[s.Slot] = i
	}
	return nil
}

// semverRe is a pragmatic SemVer matcher: MAJOR.MINOR.PATCH with optional
// prerelease and build metadata. Sufficient for immutable version pinning.
var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// toolchainRe constrains source.toolchain to a safe charset. The toolchain is
// part of the build cache-key/path (CacheKey), so an unconstrained value could
// inject path separators or ".." and escape the build cache root.
var toolchainRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ociDigestRe matches an image config ID: optional sha256: prefix + 64 hex.
var ociDigestRe = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)

// settingsNameRe is the grammar for a settings group/param/secret name — the
// same grammar as secret-service slot names, since a settings secret name
// becomes part of a Bao path as a derived slot.
var settingsNameRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// codeNameRe is the grammar of a code named in the manifest: a platform OAuth
// provider in secrets[].oauth_fallback and a skill fault code in
// login_error_codes. Both are compared verbatim with values the platform
// produces, so the grammar stays lower-case snake_case, bounded like the
// settings names.
var codeNameRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// IsValidSecretSlotName reports whether name fits the grammar of a secret slot.
// A slot becomes a secret-service path segment, so it shares settingsNameRe;
// the Iskra runtime delegates here so publication and runtime cannot drift.
func IsValidSecretSlotName(name string) bool { return settingsNameRe.MatchString(name) }

// settingsParamTypes is the allowlist of settings param types.
var settingsParamTypes = map[string]struct{}{"string": {}, "number": {}, "boolean": {}, "enum": {}}

// baseCapabilities is the frozen v1 set of neutral capability names (design §5.2,
// ADR-079). llm/progress replace the retired iskra.* namespace; progress
// has no provider yet (a tool requiring it is deactivated at tools/list, §6.2).
// create_skill is a mutating Iskra-side capability restricted to the skill-god
// bundle by the capbackend guard (see docs/plans/2026-07-01-skill-god-design.md §3.2).
// list_skills/set_skill_mode/delete_skill/read_skill/update_skill are Iskra-side
// lifecycle-management capabilities, likewise restricted to the skill-god bundle
// by the capbackend guard; read_skill returns the current published
// description/body/version of a caller-owned markdown skill so an update edits
// the actual current text instead of a from-memory reconstruction.
// move_skill_to_org hands a personal skill over to the caller's organization; it
// is skill-god-only by the same capbackend guard, which also enforces ownership
// from the signed session rather than the argument.
// author_init/submit_skill_source author code skills from chat,
// also skill-god-only (Phase 2). run_files is read-only access to the invoking
// run's own workspace files, scoped exclusively from the signed ext.routing
// session (never guest args) — see
// docs/superpowers/plans/2026-07-18-cbo-docflow-impl.md, decision D2.
// open_secrets_ui opens the SkillSecretsDialog over the chat for a target
// skill, likewise skill-god-only (forbiddenChatCapabilities in skillcode).
// describe_skill_config returns read-only config schema (param definitions and
// group secrets without values) for a target skill from chat; skill-god-only.
// set_skill_config writes the non-secret parameters of a settings group of a
// target skill from chat; key values go only through open_secrets_ui.
// skill-god-only (forbiddenChatCapabilities in skillcode).
// email is the neutral IMAP/SMTP capability; caldav is the neutral CalDAV
// capability; exchange is the neutral Microsoft Exchange (EWS) capability;
// webdav is the neutral WebDAV file-storage capability
// (ADR-109 precedent: a separate capability name sharing internals, same as
// caldav/carddav/webdav). All four are conn_from capabilities: their
// connection settings group is referenced via config.conn_from and
// cross-checked in validateDAVConnRefs. webdav accepts one more config key,
// allowlist_from, naming a system-only settings group that lists the internal
// hosts an administrator opened for it (validateWebdavAllowlistRefs). A bundle
// declaring email, caldav, exchange or webdav in any tool must not declare
// settings or secret in any tool (validateDAVSettingsBan) — that is what keeps
// the decrypted connection password host-side and out of guest reach.
// session_file/usage are internal transport names: validation/codegen support
// first-party manifests, while platform ingest and capbackend restrict
// execution to an exact trusted system-bundle allowlist.
// market_search/market_detail/market_install/market_uninstall/market_update_pin/
// market_set_groups/market_publish/market_cancel_publish/market_delist/
// market_author_status/list_submissions/cancel_submission/build_status/
// submission_status:
// marketplace/status capabilities are skill-god-only; platform capbackend
// enforces the bundle guard.
// copy_skill/skill_versions/read_skill_files: copies, versions and files of
// skills from chat — create a copy of a visible skill, read the version
// history, roll back, update a copy from its source, switch automatic updates,
// diff two versions and read any visible skill's files as data. skill-god-only;
// platform capbackend enforces the bundle guard and takes the identity from the
// signed session.
// org_skills is the owner skill's capability: reading and managing the personal
// skills of an organisation's members on behalf of its owner or admin. It is
// served only for the first-party org-skills bundle: platform capbackend
// enforces the bundle guard, takes the caller from the signed session and
// dispatches every action through the platform registry of owner-surface
// operations.
// sleep is a host-side pause for polling async work (in-process, same class as
// log/now/random); this extension of the frozen set is recorded in an ADR
// (§5.1 of the neuro-skills design).
// mcp is the host-side transport to one remote MCP server; its per-tool config
// (endpoint, auth block naming the token source, tools allowlist) is parsed by
// ParseMCPCapabilityConfig. See
// docs/plans/2026-09-14-plaud-skill-oauth-design.md — «I.3» and
// docs/plans/2026-09-18-mcp-open-capability-design.md — «1. Форма конфига».
// mcp_probe reports what an MCP server offers at a URL the guest names, before
// a skill exists for it, and http_probe answers one read-only HTTPS request to
// a URL the guest names with the raw response — the generic half of the same
// reconnaissance. Their target comes from the arguments rather than from
// trusted manifest config, so validation and codegen support them while the
// runtime restricts execution to an exact allowlist of bundle names configured
// per deployment (MCPHUB_PROBE_BUNDLES) — an unset allowlist opens them to
// nobody. See docs/plans/2026-09-18-mcp-open-capability-design.md — «5.1.
// mcp_probe» and «5.2. http_probe».
var baseCapabilities = map[string]struct{}{
	"telegram_user": {}, "http": {}, "kv": {}, "store": {}, "secret": {}, "oauth": {}, "log": {}, "now": {}, "random": {}, "sleep": {},
	"llm": {}, "progress": {}, "show_view": {}, "request_input": {},
	"create_skill": {}, "artifact": {}, "settings": {}, "run_files": {}, "session_file": {}, "usage": {},
	"list_skills": {}, "set_skill_mode": {}, "delete_skill": {}, "read_skill": {}, "update_skill": {},
	"move_skill_to_org": {},
	"author_init":       {}, "submit_skill_source": {}, "open_secrets_ui": {},
	"describe_skill_config": {}, "set_skill_config": {},
	"market_search": {}, "market_detail": {}, "market_install": {}, "market_uninstall": {},
	"market_update_pin": {}, "market_set_groups": {}, "market_publish": {}, "market_cancel_publish": {},
	"market_delist": {}, "market_author_status": {}, "list_submissions": {}, "cancel_submission": {}, "hide_submission": {},
	"build_status": {}, "submission_status": {}, "email": {}, "caldav": {}, "carddav": {}, "exchange": {}, "webdav": {}, "webhook_inbox": {},
	"copy_skill": {}, "skill_versions": {}, "read_skill_files": {},
	"html_sanitize": {},
	"org_insights":  {},
	"org_skills":    {},
	"mcp":           {},
	"mcp_probe":     {},
	"http_probe":    {},
}

// probeCapabilities are the reconnaissance capabilities: both take their target
// from the guest's arguments, so neither reads anything from the manifest and
// both refuse a config block instead of ignoring it.
//
// Reconnaissance capabilities use "<protocol>_probe" names and must also be
// registered capabilities: an unregistered name here would make its config
// refusal dead code, while a probe registered in baseCapabilities alone would
// silently accept the config the other probes refuse.
var probeCapabilities = map[string]bool{"mcp_probe": true, "http_probe": true}

// davConnRequiredParams are the conn_from capabilities (validateConnFromCapability,
// validateDAVConnRefs): each key names a capability whose config.conn_from
// must reference a declared settings group, and the value lists that group's
// required string params (every capability here additionally requires a
// group secret named "password", checked separately in validateDAVConnRefs).
// Membership in this map — not a parallel set — is what governs which
// capabilities get the conn_from local/cross-ref checks, so a capability and
// its required-param shape can never drift apart. Every name here must be
// registered, and every registered DAV capability in davBundleCapabilities
// must have a connection shape here. See TestValidate_DAVConnectionContracts
// and TestDAVBundleForbidsSettingsAndSecret for the public connection and
// credential-isolation contracts.
var davConnRequiredParams = map[string][]string{
	"email":    {"imap_host", "smtp_host", "login"},
	"caldav":   {"login"},
	"carddav":  {"login"},
	"exchange": {"server", "login"}, // Microsoft Exchange (EWS) connection.
	// webdav: server is mandatory (a WebDAV collection has no discovery
	// protocol of its own, unlike caldav), and it is the base of every path.
	"webdav": {"login", "server"},
}

// webdavAllowlistKey is the second, webdav-only config key
// (validateConnFromCapability, validateWebdavAllowlistRefs): it names the
// system-only settings group whose allowed_hosts param lists the internal
// WebDAV servers an administrator opened for the skill. Omitting it keeps the
// provider on its strict policy — no allowlist, no relaxation.
//
// webdavAllowlistParam is the single string param that group must declare.
const (
	webdavAllowlistKey   = "allowlist_from"
	webdavAllowlistParam = "allowed_hosts"
)

// davConnOptionalParam is one optionally-declared connection param whose type
// is checked ONLY when the settings group declares it (unlike
// davConnRequiredParams, absence is not an error).
type davConnOptionalParam struct {
	name  string
	types []string // allowed SettingsParam.Type values
}

// davConnOptionalParams lists, per capability, the optional connection params
// validated by type when present. caldav's server/work_hours are host-resolved
// free-form strings; timezone may be declared as either enum (a fixed
// picklist) or string (free-form IANA name) — the caldav skill manifest
// (Task 15) uses enum, so the validator must not be stricter than that shape.
var davConnOptionalParams = map[string][]davConnOptionalParam{
	"carddav": {{"server", []string{"string"}}},
	"caldav": {
		{"server", []string{"string"}},
		{"timezone", []string{"string", "enum"}},
		{"work_hours", []string{"string"}},
	},
}

// davBundleCapabilities is the superset of DAV/email capabilities that trigger
// validateDAVSettingsBan when present anywhere in a bundle.
var davBundleCapabilities = []string{"email", "caldav", "exchange", "carddav", "webdav"}

// CapabilityNames returns the frozen v1 baseCapabilities allowlist in sorted
// order. baseCapabilities itself stays unexported — the set an author-facing
// package derives from a submission gate must trace to one source, not a
// second literal that can drift from it — so this is the only way for a
// consumer outside manifest (skillfactory's chat-submission allowlist minus
// its own forbidden-list, for the AI moderation prompt) to read it.
func CapabilityNames() []string {
	names := make([]string, 0, len(baseCapabilities))
	for n := range baseCapabilities {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// baseCapabilityHint is the pipe-joined form of CapabilityNames, used in the
// "unknown capability" error hint so it never drifts from the allowlist when
// a capability is added or removed.
var baseCapabilityHint = strings.Join(CapabilityNames(), "|")

// maxMemoryMB caps memory_mb for wasm-per-call. wazero's
// WithMemoryLimitPages(mb*16) panics when the page count exceeds 65536
// (mb > 4096), so the validator rejects it (design §8.1). The cap is
// wasm-specific — container memory is bounded by the container runtime.
const maxMemoryMB = 4096

// maxTimeoutS is the hub's absolute cap on active runtime execution. Above
// StandardTimeoutS it applies only to manifests that StandardTimeoutS does not
// restrict (see validateExtendedTimeout).
//
// maxInteractionTimeoutS separately caps the aggregate request_input wait. The
// execution budget is paused while waiting, so extending this user-facing budget
// does not extend active runtime execution or its watchdog. Both limits are far
// below the int64-nanosecond overflow threshold at downstream time.Duration
// conversion sites.
const (
	maxTimeoutS            = 1800
	maxInteractionTimeoutS = 1800
)

// StandardTimeoutS is the standard ceiling on runtime.quotas.timeout_s. The
// platform admits a longer call quota (up to maxTimeoutS) only for trusted
// paid-call bundles, which run wasm-per-call without request_input; that
// policy lives in the platform, not in the hub. As defense in depth the hub
// admits a longer quota only for that shape — wasm-per-call without
// request_input or an interaction budget — and keeps every other manifest at
// this ceiling, including an executing runtime kind added later, until it is
// admitted explicitly (see validateExtendedTimeout); a prompt skill does not
// execute and its quotas stay unchecked. Properties a longer quota breaks:
//   - request_input or interaction_timeout_s > 0: the interactive invoke token
//     lifetime is sized for this execution budget plus the interaction budget;
//   - container-long-running: the busy-watchdog (core/runtime
//     wedgeThresholdFor) keeps its ten-minute floor only while one call is
//     bounded by five minutes.
const StandardTimeoutS = 300

// Background interval bounds: the floor stops accidental busy-loops, the
// ceiling keeps "runs at least daily" an invariant the runner can rely on.
const (
	minBackgroundIntervalS = 60
	maxBackgroundIntervalS = 86400
)

// maxLaunchPromptBytes caps launch.prompt: the prompt is sent verbatim into
// the skill's persistent chat on every "Run" click, so an unbounded value
// would let a manifest inflate chat history/LLM context per launch.
const maxLaunchPromptBytes = 4 * 1024

// Scenario limits mirror the platform's runtime scenario validator
// (services/skillfactory/scenarios) so a manifest that passes here always
// seeds cleanly.
const (
	maxScenariosPerBundle   = 50
	maxScenarioNameRunes    = 128
	maxScenarioDescRunes    = 1024
	maxScenarioSteps        = 20
	maxScenarioTitleRunes   = 200
	maxScenarioDetailBytes  = 4096
	maxScenarioContextBytes = 16384
)

// maxTitleRunes caps optional display labels (bundle title, secret slot
// label): they are single-line picker/form strings, not descriptions.
const maxTitleRunes = 80

// maxLoginErrorCodes caps login_error_codes: a bundle names the few codes its
// guest returns when an external service rejected its key or sign-in.
const maxLoginErrorCodes = 16

// ValidateTitle checks the optional skill title using the same single-line
// and length constraints as manifest validation. Surrounding space is ignored.
func ValidateTitle(title string) error { return validateTitle("title", title) }

// validateTitle checks an optional human-readable label named field. A
// whitespace-only value equals absent (consumers trim before use), so only
// structural violations fail: a multi-line value or an over-long one.
func validateTitle(field, title string) error {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return nil
	}
	if strings.ContainsAny(trimmed, "\n\r") {
		return fmt.Errorf("manifest: %s must be a single line", field)
	}
	if len([]rune(trimmed)) > maxTitleRunes {
		return fmt.Errorf("manifest: %s exceeds %d runes", field, maxTitleRunes)
	}
	return nil
}

// Validate checks a manifest against the v1 spec, failing fast on the first
// violation. Errors wrap a field name so callers (and tests) can identify the
// rule that fired.
func Validate(m *Manifest) error {
	if m.SchemaVersion < 1 || m.SchemaVersion > CurrentSchemaVersion {
		return fmt.Errorf("manifest: unsupported schema_version %d (this hub supports 1..%d)", m.SchemaVersion, CurrentSchemaVersion)
	}
	if m.Bundle == "" {
		return fmt.Errorf("manifest: bundle is required")
	}
	// Bundle-name grammar (см. docs/plans/2026-07-02-authz-full-migration-design.md — §3.6):
	// the bundle name is an opaque identifier that must not contain '@'. The
	// per-invoke capability-token claim encodes "bundle@version" and is split on
	// the LAST '@' (splitBundleClaim / capbackend.bundleID share this grammar).
	// Allowing '@' inside a name would let a bundle "victim@shadow" register such
	// that a claim "victim@shadow@1.0.0" aliases the secret namespace of the
	// unrelated bundle "victim" — a cross-bundle secret read (issue #603). Rejecting
	// '@' at registration is the first defense-in-depth layer; the parser using the
	// last '@' is the second (for names admitted before this rule existed).
	if strings.Contains(m.Bundle, "@") {
		return fmt.Errorf("manifest: bundle %q must not contain '@' (reserved as bundle@version separator)", m.Bundle)
	}
	if !semverRe.MatchString(m.Version) {
		return fmt.Errorf("manifest: version %q is not valid semver", m.Version)
	}
	if err := validateTitle("title", m.Title); err != nil {
		return err
	}

	if err := validateSource(m.Source); err != nil {
		return err
	}
	if err := validateRuntime(m.Runtime); err != nil {
		return err
	}
	if err := validateExtendedTimeout(m); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(m.Tools))
	for _, tool := range m.Tools {
		if err := validateTool(tool); err != nil {
			return err
		}
		if _, dup := seen[tool.ID]; dup {
			return fmt.Errorf("manifest: duplicate tool id %q", tool.ID)
		}
		seen[tool.ID] = struct{}{}
	}
	if err := validateACL(m.ACL); err != nil {
		return err
	}
	if err := validateProjectInstruction(m); err != nil {
		return err
	}
	if m.Background != nil {
		if m.Background.Tool == "" {
			return fmt.Errorf("manifest: background.tool is required when background is set")
		}
		if _, ok := seen[m.Background.Tool]; !ok {
			return fmt.Errorf("manifest: background.tool %q is not a declared tool", m.Background.Tool)
		}
		if m.Background.IntervalS < minBackgroundIntervalS || m.Background.IntervalS > maxBackgroundIntervalS {
			return fmt.Errorf("manifest: background.interval_s %d out of range [%d, %d]",
				m.Background.IntervalS, minBackgroundIntervalS, maxBackgroundIntervalS)
		}
	}
	// request_input requires the pausable WASM runtime and an explicit
	// interaction_timeout_s (A4 Phase 2). The container path does not pause its
	// execution budget while waiting, so accepting the capability there would
	// promise semantics the runtime cannot enforce.
	if requiresInteractionTimeout(m) {
		if m.Runtime.Kind != "wasm-per-call" {
			return fmt.Errorf("manifest: request_input requires runtime.kind wasm-per-call")
		}
		if m.Runtime.Quotas.InteractionTimeoutS <= 0 {
			return fmt.Errorf("manifest: runtime.quotas.interaction_timeout_s is required and must be > 0 when request_input is declared")
		}
	}
	// Markdown-specific invariants: no runtime execution, so capabilities and
	// secrets are not applicable; each tool must supply a .md body_file.
	if m.Source.Language == "markdown" {
		if len(m.Secrets) > 0 {
			return fmt.Errorf("manifest: markdown bundles must not declare secrets")
		}
		for _, t := range m.Tools {
			if len(t.CapabilitiesRequired) > 0 {
				return fmt.Errorf("manifest: markdown tool %q must not require capabilities", t.ID)
			}
			if t.BodyFile == "" {
				return fmt.Errorf("manifest: markdown tool %q requires body_file", t.ID)
			}
			if !strings.HasSuffix(t.BodyFile, ".md") {
				return fmt.Errorf("manifest: markdown tool %q body_file %q must end with .md", t.ID, t.BodyFile)
			}
		}
	}
	if err := validateSecretScopes(m); err != nil {
		return err
	}
	if err := validateSecretPresentation(m); err != nil {
		return err
	}
	if err := validateLoginErrorCodes(m); err != nil {
		return err
	}
	if err := validateVPNSlots(m); err != nil {
		return err
	}
	if err := validateHostsFromSecretsSlots(m); err != nil {
		return err
	}
	if err := validateMCPAuthSlots(m); err != nil {
		return err
	}
	if err := validateKVScopeConsistency(m); err != nil {
		return err
	}
	if err := validateSettings(m); err != nil {
		return err
	}
	if err := validateHostsFromParamsRefs(m); err != nil {
		return err
	}
	// The settings/secret ban runs BEFORE the connection-shape cross-check so
	// a bundle that violates both rules at once (banned capability AND an
	// incomplete conn group) reports the security-relevant ban first.
	if err := validateDAVSettingsBan(m); err != nil {
		return err
	}
	if err := validateDAVConnRefs(m); err != nil {
		return err
	}
	if err := validateWebdavAllowlistRefs(m); err != nil {
		return err
	}
	if err := validateLaunch(m); err != nil {
		return err
	}
	if err := validateScenarios(m); err != nil {
		return err
	}
	// Cross-field consistency runs last so field-level errors take precedence.
	return validateSourceRuntimeConsistency(m.Source, m.Runtime)
}

// validateSecretScopes enforces the platform secret-scope vocabulary for every
// declared slot: empty (the platform derives it from the submission target) or
// one of account|profile|org|system. Anything else used to publish fine and
// then fail-close at runtime, leaving the slot dead on arrival (unfillable in
// the UI). Not to be confused with the ACL vocabulary instance|tenant|principal.
func validateSecretScopes(m *Manifest) error {
	for _, s := range m.Secrets {
		switch s.Scope {
		case "", "account", "profile", "org", "system":
		case "installation":
			// Virtual manifest scope of a marketplace bundle: the platform
			// materializes it into profile or org by the chosen installation
			// target, so it never reaches secret storage paths or policies.
		default:
			return fmt.Errorf("manifest: secret %q scope %q invalid (want empty or account|profile|org|system|installation)", s.Slot, s.Scope)
		}
	}
	return nil
}

// validateSecretPresentation checks the form-facing fields of top-level
// secrets: the optional label follows the bundle title rules, and
// oauth_fallback names a platform OAuth provider. A reserved oauth_* slot is
// the platform OAuth token itself, so it cannot be a manual fallback for one.
func validateSecretPresentation(m *Manifest) error {
	for _, s := range m.Secrets {
		if err := validateTitle(fmt.Sprintf("secret %q title", s.Slot), s.Title); err != nil {
			return err
		}
		if s.OAuthFallback == "" {
			continue
		}
		if !codeNameRe.MatchString(s.OAuthFallback) {
			return fmt.Errorf("manifest: secret %q oauth_fallback %q invalid (grammar [a-z0-9_]{1,64})", s.Slot, s.OAuthFallback)
		}
		if strings.HasPrefix(strings.ToLower(s.Slot), "oauth_") {
			return fmt.Errorf("manifest: secret %q is a platform OAuth slot and cannot declare oauth_fallback", s.Slot)
		}
	}
	return nil
}

// validateLoginErrorCodes checks the optional login_error_codes list: at most
// maxLoginErrorCodes distinct snake_case codes. An absent field (nil) and an
// empty list are both valid and mean different things to the platform.
func validateLoginErrorCodes(m *Manifest) error {
	if m.LoginErrorCodes == nil {
		return nil
	}
	codes := *m.LoginErrorCodes
	if len(codes) > maxLoginErrorCodes {
		return fmt.Errorf("manifest: login_error_codes has %d entries (max %d)", len(codes), maxLoginErrorCodes)
	}
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		if !codeNameRe.MatchString(code) {
			return fmt.Errorf("manifest: login_error_codes entry %q invalid (grammar [a-z0-9_]{1,64})", code)
		}
		if _, dup := seen[code]; dup {
			return fmt.Errorf("manifest: login_error_codes entry %q is duplicated", code)
		}
		seen[code] = struct{}{}
	}
	return nil
}

// validateVPNSlots enforces the via_vpn↔slot linkage across tools and secrets:
// each vpn_slot must reference a declared secret whose name has the vpn_ prefix
// and whose scope is profile|org|system (account subject is absent from invoke
// claims — design §1). See docs/superpowers/specs/2026-07-08-skill-vpn-connect-design.md.
func validateVPNSlots(m *Manifest) error {
	secretByName := make(map[string]Secret, len(m.Secrets))
	for _, s := range m.Secrets {
		secretByName[s.Slot] = s
	}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "http" {
				continue
			}
			if viaVPN, _ := c.Config["via_vpn"].(bool); !viaVPN {
				continue
			}
			slot, _ := c.Config["vpn_slot"].(string)
			s, ok := secretByName[slot]
			if !ok {
				return fmt.Errorf("manifest: tool %q vpn_slot %q is not a declared secret", t.ID, slot)
			}
			if !strings.HasPrefix(s.Slot, "vpn_") {
				return fmt.Errorf("manifest: tool %q vpn_slot %q must have the vpn_ prefix", t.ID, slot)
			}
			switch s.Scope {
			case "profile", "org", "system":
			default:
				return fmt.Errorf("manifest: vpn slot %q scope %q invalid (want profile|org|system)", slot, s.Scope)
			}
		}
	}
	return nil
}

// validateHostsFromSecretsSlots enforces the hosts_from_secrets↔slot linkage:
// every listed slot must be a declared secret without a reserved prefix
// (vpn_/oauth_ slots are consumed by the platform, never by the http egress
// allowlist). See docs/superpowers/specs/2026-07-15-onec-universal-skill-design.md.
func validateHostsFromSecretsSlots(m *Manifest) error {
	secretByName := make(map[string]Secret, len(m.Secrets))
	for _, s := range m.Secrets {
		secretByName[s.Slot] = s
	}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "http" {
				continue
			}
			raw, ok := c.Config["hosts_from_secrets"]
			if !ok {
				continue
			}
			slots, _ := toStringSlice(raw)
			for _, slot := range slots {
				if _, declared := secretByName[slot]; !declared {
					return fmt.Errorf("manifest: tool %q hosts_from_secrets slot %q is not a declared secret", t.ID, slot)
				}
				lower := strings.ToLower(slot)
				if strings.HasPrefix(lower, "vpn_") || strings.HasPrefix(lower, "oauth_") {
					return fmt.Errorf("manifest: tool %q hosts_from_secrets slot %q must not use a reserved prefix", t.ID, slot)
				}
			}
		}
	}
	return nil
}

// validateMCPAuthSlots enforces the mcp auth.secret↔slot linkage: a config
// with auth kind bearer takes its credential from a slot the bundle itself
// declares, either directly or through a static settings group. parseMCPAuth already
// measures the name by the slot grammar and refuses the platform-managed
// oauth_/vpn_ prefixes; only the declaration can be cross-checked here, where
// secrets and settings groups are visible. A settings slot must be static:
// one non-repeatable group with one scope, since bearer config cannot select
// a group instance or resolve an effective scope. The slot must have exactly
// one declaration, matching the runtime's rejection of ambiguous names.
// Without a declaration, a typo passes submit and fails at runtime, where
// nothing names the slot.
// Dynamic OAuth connections require one explicit read-only profile secret
// oauth_mcp_<connection> and bind the same normalized endpoint in every tool.
// It also refuses MCPSlotScopeKey in an authored
// config: ParseMCPCapabilityConfig has to tolerate that key because the
// resolver injects it at invoke time, but a manifest under validation here is
// always the authored source, never the resolver's enriched per-invoke map, so
// the same tolerance would let a manifest author write a transport option the
// parser is meant to keep out of their hands.
// See docs/plans/2026-09-18-mcp-open-capability-design.md — "2. Три источника
// токена".
func validateMCPAuthSlots(m *Manifest) error {
	declarations := make(map[string]int, len(m.Secrets))
	secrets := make(map[string]Secret, len(m.Secrets))
	for _, s := range m.Secrets {
		declarations[s.Slot]++
		secrets[s.Slot] = s
	}
	groupSlots := make(map[string]SettingsGroup)
	for _, group := range m.Settings {
		for _, secret := range group.Secrets {
			slot := group.Group + "_" + secret.Name
			declarations[slot]++
			groupSlots[slot] = group
		}
	}
	connectionEndpoints := make(map[string]string)
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "mcp" {
				continue
			}
			if _, ok := c.Config[MCPSlotScopeKey]; ok {
				return fmt.Errorf("manifest: tool %q mcp config must not declare %q (injected by the host at invoke)", t.ID, MCPSlotScopeKey)
			}
			cfg, err := ParseMCPCapabilityConfig(c.Config)
			if err != nil {
				return fmt.Errorf("manifest: tool %q: %w", t.ID, err)
			}
			if cfg.Auth.Connection != "" {
				slot := "oauth_" + cfg.Auth.Provider
				s, declared := secrets[slot]
				if !declared || declarations[slot] != 1 || s.Scope != "profile" || s.Writable {
					return fmt.Errorf("manifest: tool %q mcp connection %q requires exactly one explicit secret %q with scope profile and writable false", t.ID, cfg.Auth.Connection, slot)
				}
				if endpoint, seen := connectionEndpoints[cfg.Auth.Connection]; seen && endpoint != cfg.Endpoint {
					return fmt.Errorf("manifest: mcp connection %q must use one endpoint across all tools", cfg.Auth.Connection)
				}
				connectionEndpoints[cfg.Auth.Connection] = cfg.Endpoint
				continue
			}
			if cfg.Auth.Kind != MCPAuthBearer {
				continue
			}
			slot := cfg.Auth.Secret
			if declarations[slot] > 1 {
				return fmt.Errorf("manifest: tool %q mcp auth secret %q has ambiguous declarations", t.ID, slot)
			}
			if group, ok := groupSlots[slot]; ok {
				if group.Repeatable != nil || len(group.Scopes) != 1 {
					return fmt.Errorf("manifest: tool %q mcp auth settings secret %q requires a non-repeatable group with one scope", t.ID, slot)
				}
				continue
			}
			if declarations[slot] == 0 {
				return fmt.Errorf("manifest: tool %q mcp auth secret %q is not a declared secret", t.ID, slot)
			}
		}
	}
	return nil
}

// validateSettings enforces the grammar and invariants of the settings
// section (spec §1): group/param/secret names, scope vocabulary, param
// type/default consistency, and the derived-slot namespace for group secrets.
func validateSettings(m *Manifest) error {
	if len(m.Settings) == 0 {
		return nil
	}
	if m.Source.Language == "markdown" {
		return fmt.Errorf("manifest: markdown bundles must not declare settings")
	}
	topSlots := make(map[string]struct{}, len(m.Secrets))
	for _, s := range m.Secrets {
		topSlots[s.Slot] = struct{}{}
	}
	derived := map[string]struct{}{}
	groups := map[string]struct{}{}
	for _, g := range m.Settings {
		if !settingsNameRe.MatchString(g.Group) {
			return fmt.Errorf("manifest: settings group %q invalid (grammar [a-z0-9_]{1,64})", g.Group)
		}
		// "__" is reserved for the storage group of a repeatable instance
		// (<base_group>__<hex>): keeping it out of manifest names is what makes
		// a generated storage group unable to collide with a declared one.
		if strings.Contains(g.Group, settingsInstanceGroupSep) {
			return fmt.Errorf("manifest: settings group %q must not contain %q (reserved for repeatable instances)", g.Group, settingsInstanceGroupSep)
		}
		lower := strings.ToLower(g.Group)
		if strings.HasPrefix(lower, "vpn_") || strings.HasPrefix(lower, "oauth_") {
			return fmt.Errorf("manifest: settings group %q must not use a reserved prefix", g.Group)
		}
		if _, dup := groups[g.Group]; dup {
			return fmt.Errorf("manifest: duplicate settings group %q", g.Group)
		}
		groups[g.Group] = struct{}{}
		if err := validateGroupScopes(g); err != nil {
			return err
		}
		names := map[string]struct{}{}
		for _, p := range g.Params {
			if err := validateSettingsParam(g.Group, p); err != nil {
				return err
			}
			if _, dup := names[p.Name]; dup {
				return fmt.Errorf("manifest: settings group %q: duplicate name %q", g.Group, p.Name)
			}
			names[p.Name] = struct{}{}
		}
		for _, sec := range g.Secrets {
			if !settingsNameRe.MatchString(sec.Name) {
				return fmt.Errorf("manifest: settings group %q secret %q invalid (grammar [a-z0-9_]{1,64})", g.Group, sec.Name)
			}
			if _, dup := names[sec.Name]; dup {
				return fmt.Errorf("manifest: settings group %q: duplicate name %q", g.Group, sec.Name)
			}
			names[sec.Name] = struct{}{}
			slot := g.Group + "_" + sec.Name
			if len(slot) > 64 {
				return fmt.Errorf("manifest: derived slot %q exceeds 64 chars", slot)
			}
			if _, dup := derived[slot]; dup {
				return fmt.Errorf("manifest: derived slot %q collides across settings groups", slot)
			}
			derived[slot] = struct{}{}
			if _, dup := topSlots[slot]; dup {
				return fmt.Errorf("manifest: derived slot %q collides with a declared secrets slot", slot)
			}
			// The reserved-prefix check runs on the DERIVED slot as a whole, not
			// just the group name: group "vpn" + secret "conn" yields slot
			// "vpn_conn" — a platform VPN/OAuth slot whose read by guest code
			// would leak credentials (adversarial review finding). The second
			// layer is the isReservedSlot guard in capbackend.
			slotLower := strings.ToLower(slot)
			if strings.HasPrefix(slotLower, "vpn_") || strings.HasPrefix(slotLower, "oauth_") {
				return fmt.Errorf("manifest: derived slot %q must not use a reserved prefix", slot)
			}
		}
	}
	if err := validateKnowledgeMapGroups(m.Settings); err != nil {
		return err
	}
	if err := validateSettingsGroupNamespaces(m.Settings); err != nil {
		return err
	}
	for _, g := range m.Settings {
		if err := validateRepeatableGroup(g); err != nil {
			return err
		}
	}
	return nil
}

// settingsInstanceGroupSep separates the base group from the per-instance
// suffix in the storage group of a repeatable instance.
const settingsInstanceGroupSep = "__"

// maxSettingsInstances is the platform ceiling on one effective collection of
// a repeatable group. The instance catalog enforces the same number as a
// storage constraint (unique ordinal 1..maxSettingsInstances), so a manifest
// may never ask for more than the schema can hold.
const maxSettingsInstances = 10

// instanceSuffixSample is the shape of a generated instance suffix (16 hex
// digits): manifest validation measures the real slot length against it.
const instanceSuffixSample = "0123456789abcdef"

// validateSettingsGroupNamespaces rejects settings group names whose slot
// namespaces overlap: a group `mail` derives slots `mail_<secret>`, so a second
// group `mail_archive` with secret `token` would own `mail_archive_token` —
// indistinguishable from `mail`'s own secret named `archive_token`. Instance
// cleanup deletes by storage-group prefix and would then wipe the other group's
// credential (issue #1848).
func validateSettingsGroupNamespaces(groups []SettingsGroup) error {
	for i := range groups {
		for j := range groups {
			if i == j {
				continue
			}
			// Запрет нужен только там, где уборка экземпляра разбирает слоты по
			// префиксу storage-группы, то есть у repeatable-группы. Обычные
			// группы удаляют объявленные слоты поимённо, и пара mail /
			// mail_archive у них была и остаётся валидной (issue #1848).
			if groups[i].Repeatable == nil {
				continue
			}
			if strings.HasPrefix(groups[j].Group, groups[i].Group+"_") {
				return fmt.Errorf("manifest: settings group %q shares the slot namespace of group %q", groups[j].Group, groups[i].Group)
			}
		}
	}
	return nil
}

// validateRepeatableGroup enforces the repeatable declaration (issue #1848):
// a bounded number of equal instances, a label taken from a required string
// param of the same group, and no system scope — the platform-wide system
// instance is a singleton edited by an Iskra admin, not a user collection.
func validateRepeatableGroup(g SettingsGroup) error {
	if g.Repeatable == nil {
		return nil
	}
	if g.Repeatable.MaxInstances < 2 || g.Repeatable.MaxInstances > maxSettingsInstances {
		return fmt.Errorf("manifest: settings group %q repeatable.max_instances = %d, want 2..%d", g.Group, g.Repeatable.MaxInstances, maxSettingsInstances)
	}
	for _, sc := range g.Scopes {
		if sc == "system" {
			return fmt.Errorf("manifest: repeatable settings group %q must not include system scope", g.Group)
		}
	}
	if g.Repeatable.LabelFrom == "" {
		return fmt.Errorf("manifest: repeatable settings group %q requires repeatable.label_from", g.Group)
	}
	if constraints := g.Repeatable.LabelConstraints; constraints != nil {
		if constraints.MinLength < 0 || constraints.MaxLength < 0 {
			return fmt.Errorf("manifest: settings group %q repeatable.label_constraints length bounds must be non-negative", g.Group)
		}
		if constraints.MaxLength > 0 && constraints.MaxLength < constraints.MinLength {
			return fmt.Errorf("manifest: settings group %q repeatable.label_constraints max_length must be at least min_length", g.Group)
		}
	}
	// An instance stores its secret under `<group>__<16 hex>_<secret>`, not
	// under `<group>_<secret>`: validating only the short form would publish a
	// manifest whose every account creation fails on the 64-char slot limit
	// after the catalog and params writes.
	for _, sec := range g.Secrets {
		// A secret name may not start with "_": the slot of a migrated instance
		// is `<group>_<name>`, while the slots of collection instances are
		// `<group>__<hex>_<name>`. A leading underscore makes the two shapes
		// indistinguishable, and instance cleanup then cannot tell whose slot it
		// is looking at (issue #1848).
		if strings.HasPrefix(sec.Name, "_") {
			return fmt.Errorf("manifest: repeatable settings group %q secret %q must not start with underscore", g.Group, sec.Name)
		}
		slot := g.Group + settingsInstanceGroupSep + instanceSuffixSample + "_" + sec.Name
		if len(slot) > 64 {
			return fmt.Errorf("manifest: repeatable settings group %q derives instance slot %q longer than 64 chars", g.Group, slot)
		}
	}
	for _, p := range g.Params {
		if p.Name != g.Repeatable.LabelFrom {
			continue
		}
		if p.Type != "string" || !p.Required {
			return fmt.Errorf("manifest: settings group %q repeatable.label_from %q must be a required string param", g.Group, p.Name)
		}
		return nil
	}
	return fmt.Errorf("manifest: settings group %q repeatable.label_from %q is not a declared param of the group", g.Group, g.Repeatable.LabelFrom)
}

// validateKnowledgeMapGroups enforces the knowledge_map invariants: at most one
// settings group per bundle may act as the knowledge-map connection, and its
// scopes must be a subset of {profile, org} with at least one of them present.
// The knowledge map has no system scope: at runtime resolveTarget maps a map
// group to profile|org only, so a system scope would slip past validation and
// hit the default branch (a 500 with retry semantics for the agent — a
// validator/runtime contract violation). See
// docs/superpowers/specs/2026-07-23-skill-knowledge-map-design.md.
func validateKnowledgeMapGroups(groups []SettingsGroup) error {
	kmCount := 0
	for _, g := range groups {
		if !g.KnowledgeMap {
			continue
		}
		kmCount++
		hasUserScope := false
		for _, sc := range g.Scopes {
			if sc == "system" {
				return fmt.Errorf("manifest: settings knowledge_map group %q must not include system scope (map scopes must be a subset of {profile, org})", g.Group)
			}
			if sc == "profile" || sc == "org" {
				hasUserScope = true
			}
		}
		if !hasUserScope {
			return fmt.Errorf("manifest: settings knowledge_map group %q must include profile or org scope", g.Group)
		}
	}
	if kmCount > 1 {
		return fmt.Errorf("manifest: settings: at most one group may set knowledge_map, got %d", kmCount)
	}
	return nil
}

// validateHostsFromParamsRefs links hosts_from_params ↔ settings: each ref
// group.param must point to a declared group and its string-typed param.
func validateHostsFromParamsRefs(m *Manifest) error {
	byGroup := make(map[string]map[string]SettingsParam, len(m.Settings))
	for _, g := range m.Settings {
		params := make(map[string]SettingsParam, len(g.Params))
		for _, p := range g.Params {
			params[p.Name] = p
		}
		byGroup[g.Group] = params
	}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "http" {
				continue
			}
			raw, ok := c.Config["hosts_from_params"]
			if !ok {
				continue
			}
			refs, _ := toStringSlice(raw)
			for _, ref := range refs {
				g, pn, _ := strings.Cut(ref, ".")
				params, declared := byGroup[g]
				if !declared {
					return fmt.Errorf("manifest: tool %q hosts_from_params group %q is not a declared settings group", t.ID, g)
				}
				p, declared := params[pn]
				if !declared {
					return fmt.Errorf("manifest: tool %q hosts_from_params param %q is not a declared param of group %q", t.ID, pn, g)
				}
				if p.Type != "string" {
					return fmt.Errorf("manifest: tool %q hosts_from_params param %q must be type string", t.ID, pn)
				}
			}
		}
	}
	return nil
}

// validateDAVConnRefs cross-checks every conn_from reference of a
// davConnRequiredParams capability against the declared settings groups: the
// group must exist and declare the capability-specific connection shape the
// provider resolves host-side. email declares string params imap_host,
// smtp_host, login; caldav declares string param login; webdav declares
// string params login and server — see
// davConnRequiredParams for the source of truth. Every capability here also
// needs a declared group secret password. This checks presence and type of
// the listed params, not the group's own Required flag (a param may still be
// optional from the end user's point of view; the platform-side conn
// resolver is what actually demands a value). caldav additionally allows the
// optional params in davConnOptionalParams (server, timezone, work_hours),
// type-checked only when the group declares them — an absent server means
// "auto-discover", resolved host-side at connection time.
func validateDAVConnRefs(m *Manifest) error {
	byGroup := make(map[string]map[string]SettingsParam, len(m.Settings))
	secretsByGroup := make(map[string]map[string]struct{}, len(m.Settings))
	for _, g := range m.Settings {
		params := make(map[string]SettingsParam, len(g.Params))
		for _, p := range g.Params {
			params[p.Name] = p
		}
		byGroup[g.Group] = params
		secs := make(map[string]struct{}, len(g.Secrets))
		for _, s := range g.Secrets {
			secs[s.Name] = struct{}{}
		}
		secretsByGroup[g.Group] = secs
	}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			requiredParams, ok := davConnRequiredParams[c.Name]
			if !ok {
				continue
			}
			group, _ := c.Config["conn_from"].(string)
			params, declared := byGroup[group]
			if !declared {
				return fmt.Errorf("manifest: tool %q %s conn_from group %q is not a declared settings group", t.ID, c.Name, group)
			}
			for _, name := range requiredParams {
				p, ok := params[name]
				if !ok {
					return fmt.Errorf("manifest: tool %q %s conn group %q is missing required param %q", t.ID, c.Name, group, name)
				}
				if p.Type != "string" {
					return fmt.Errorf("manifest: tool %q %s conn param %q must be type string", t.ID, c.Name, name)
				}
			}
			for _, opt := range davConnOptionalParams[c.Name] {
				p, declared := params[opt.name]
				if !declared {
					continue
				}
				if !slices.Contains(opt.types, p.Type) {
					return fmt.Errorf("manifest: tool %q %s conn param %q must be type %s", t.ID, c.Name, opt.name, strings.Join(opt.types, " or "))
				}
			}
			if _, ok := secretsByGroup[group]["password"]; !ok {
				return fmt.Errorf("manifest: tool %q %s conn group %q is missing required secret %q", t.ID, c.Name, group, "password")
			}
		}
	}
	return nil
}

// validateWebdavAllowlistRefs cross-checks every allowlist_from reference of a
// webdav capability against the declared settings groups. The referenced group
// carries the administrator's list of internal hosts the provider may reach, so
// its shape is fixed: scopes EXACTLY [system] (an end user or org admin must
// never be able to widen the network reach of a skill from their own settings
// page) and a declared string param allowed_hosts. The group is also required
// to differ from conn_from: connection credentials live under profile/org
// scope, and merging the two references would either drag the password into a
// system-managed group or the host allowlist into user-editable scope.
func validateWebdavAllowlistRefs(m *Manifest) error {
	groups := make(map[string]SettingsGroup, len(m.Settings))
	for _, g := range m.Settings {
		groups[g.Group] = g
	}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "webdav" {
				continue
			}
			allowlist, ok := c.Config[webdavAllowlistKey].(string)
			if !ok || allowlist == "" {
				continue // absent key: validateConnFromCapability already rejects a malformed one
			}
			if conn, _ := c.Config["conn_from"].(string); conn == allowlist {
				return fmt.Errorf("manifest: tool %q webdav %s group %q must differ from conn_from", t.ID, webdavAllowlistKey, allowlist)
			}
			g, declared := groups[allowlist]
			if !declared {
				return fmt.Errorf("manifest: tool %q webdav %s group %q is not a declared settings group", t.ID, webdavAllowlistKey, allowlist)
			}
			if len(g.Scopes) != 1 || g.Scopes[0] != "system" {
				return fmt.Errorf("manifest: tool %q webdav %s group %q must declare scopes [system] only", t.ID, webdavAllowlistKey, allowlist)
			}
			var found bool
			for _, p := range g.Params {
				if p.Name != webdavAllowlistParam {
					continue
				}
				found = true
				if p.Type != "string" {
					return fmt.Errorf("manifest: tool %q webdav %s param %q must be type string", t.ID, webdavAllowlistKey, webdavAllowlistParam)
				}
			}
			if !found {
				return fmt.Errorf("manifest: tool %q webdav %s group %q is missing required param %q", t.ID, webdavAllowlistKey, allowlist, webdavAllowlistParam)
			}
		}
	}
	return nil
}

// validateDAVSettingsBan enforces that a bundle declaring an email/caldav/
// carddav/webdav capability in ANY tool must not declare settings or secret
// in ANY tool. Rationale: settings/secret let a guest read decrypted values
// from secret storage — including the DAV connection password, which lives
// as a settings-group secret resolved host-side. Allowing both capabilities
// in the same bundle would let the guest read the very credential the
// conn_from indirection exists to keep out of its reach. The error names the
// offending tool so an author with many tools does not have to grep for it.
func validateDAVSettingsBan(m *Manifest) error {
	present := map[string]struct{}{}
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			present[c.Name] = struct{}{}
		}
	}
	var davFound []string
	for _, name := range davBundleCapabilities {
		if _, ok := present[name]; ok {
			davFound = append(davFound, name)
		}
	}
	if len(davFound) == 0 {
		return nil
	}
	for _, banned := range []string{"settings", "secret"} {
		for _, t := range m.Tools {
			for _, c := range t.CapabilitiesRequired {
				if c.Name != banned {
					continue
				}
				return fmt.Errorf("manifest: bundle declaring %q must not declare %q (tool %q) — credentials stay host-side",
					strings.Join(davFound, "/"), banned, t.ID)
			}
		}
	}
	return nil
}

// validateGroupScopes checks the scopes vocabulary and rejects duplicates.
func validateGroupScopes(g SettingsGroup) error {
	if len(g.Scopes) == 0 {
		return fmt.Errorf("manifest: settings group %q requires non-empty scopes", g.Group)
	}
	seen := map[string]struct{}{}
	for _, sc := range g.Scopes {
		// system: the group instance is managed platform-wide by an Iskra admin
		// (trusted system skills, e.g. pricing knobs); end users never edit it.
		if sc != "profile" && sc != "org" && sc != "system" {
			return fmt.Errorf("manifest: settings group %q scope %q invalid (want profile|org|system)", g.Group, sc)
		}
		if _, dup := seen[sc]; dup {
			return fmt.Errorf("manifest: settings group %q duplicate scope %q", g.Group, sc)
		}
		seen[sc] = struct{}{}
	}
	return nil
}

// validateSettingsParam checks a single param's grammar, type, enum values,
// and default/required consistency.
func validateSettingsParam(group string, p SettingsParam) error {
	if !settingsNameRe.MatchString(p.Name) {
		return fmt.Errorf("manifest: settings group %q param %q invalid (grammar [a-z0-9_]{1,64})", group, p.Name)
	}
	if _, ok := settingsParamTypes[p.Type]; !ok {
		return fmt.Errorf("manifest: settings group %q param %q type %q invalid (want string|number|boolean|enum)", group, p.Name, p.Type)
	}
	if p.Type == "enum" && len(p.Enum) == 0 {
		return fmt.Errorf("manifest: settings group %q param %q: enum type requires non-empty enum values", group, p.Name)
	}
	if p.Type != "enum" && len(p.Enum) > 0 {
		return fmt.Errorf("manifest: settings group %q param %q: enum values are only valid for type enum", group, p.Name)
	}
	if p.Default == nil {
		return nil
	}
	if p.Required {
		return fmt.Errorf("manifest: settings group %q param %q: required and default are mutually exclusive", group, p.Name)
	}
	if !settingsDefaultMatches(p) {
		return fmt.Errorf("manifest: settings group %q param %q: default does not match type %s", group, p.Name, p.Type)
	}
	return nil
}

// settingsDefaultMatches checks the default value's type safety; YAML decodes
// numbers into int/float64, so type "number" accepts both.
func settingsDefaultMatches(p SettingsParam) bool {
	switch p.Type {
	case "string":
		_, ok := p.Default.(string)
		return ok
	case "boolean":
		_, ok := p.Default.(bool)
		return ok
	case "number":
		switch p.Default.(type) {
		case int, int64, float64:
			return true
		}
		return false
	case "enum":
		s, ok := p.Default.(string)
		if !ok {
			return false
		}
		for _, e := range p.Enum {
			if e == s {
				return true
			}
		}
		return false
	}
	return false
}

// validateExtendedTimeout admits timeout_s above StandardTimeoutS only for a
// wasm-per-call manifest without request_input and without an interaction
// budget. It is an allowlist over executing runtimes: container-long-running
// and any executing kind added later keep the standard ceiling. A prompt
// (markdown) skill does not execute, so its quotas stay unchecked, as in
// validateRuntime.
func validateExtendedTimeout(m *Manifest) error {
	if m.Runtime.Quotas.TimeoutS <= StandardTimeoutS || m.Runtime.Kind == "prompt" {
		return nil
	}
	if m.Runtime.Kind != "wasm-per-call" {
		return fmt.Errorf("manifest: runtime.quotas.timeout_s must be <= %d for runtime.kind %q", StandardTimeoutS, m.Runtime.Kind)
	}
	if requiresInteractionTimeout(m) || m.Runtime.Quotas.InteractionTimeoutS > 0 {
		return fmt.Errorf("manifest: runtime.quotas.timeout_s must be <= %d when request_input or interaction_timeout_s is declared", StandardTimeoutS)
	}
	return nil
}

// requiresInteractionTimeout reports whether any tool in the manifest declares
// the request_input capability (A4 Phase 2).
func requiresInteractionTimeout(m *Manifest) bool {
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name == "request_input" {
				return true
			}
		}
	}
	return false
}

// validateLaunch checks the launch section (§5.1): a skill's declaration of a
// manual-run entry (persistent chat + "Run" button). Optional — a manifest
// without launch is unchanged (nil is a no-op, so this is a regression-safe
// addition to the spec).
func validateLaunch(m *Manifest) error {
	if m.Launch == nil {
		return nil
	}
	if m.Launch.Title == "" {
		return fmt.Errorf("manifest: launch.title is required")
	}
	if m.Launch.Prompt == "" {
		return fmt.Errorf("manifest: launch.prompt is required")
	}
	if len(m.Launch.Prompt) > maxLaunchPromptBytes {
		return fmt.Errorf("manifest: launch.prompt exceeds %d bytes", maxLaunchPromptBytes)
	}
	return nil
}

// validateScenarios checks author-shipped scenarios: the limits mirror the
// platform's runtime scenario validator (services/skillfactory/scenarios) so
// a manifest that passes here always seeds cleanly.
func validateScenarios(m *Manifest) error {
	if len(m.Scenarios) == 0 {
		return nil
	}
	if len(m.Scenarios) > maxScenariosPerBundle {
		return fmt.Errorf("manifest: more than %d scenarios", maxScenariosPerBundle)
	}
	seen := make(map[string]struct{}, len(m.Scenarios))
	for i, sc := range m.Scenarios {
		n := i + 1
		if strings.TrimSpace(sc.Name) == "" {
			return fmt.Errorf("manifest: scenario %d: name is required", n)
		}
		if len([]rune(sc.Name)) > maxScenarioNameRunes {
			return fmt.Errorf("manifest: scenario %d: name exceeds %d chars", n, maxScenarioNameRunes)
		}
		if _, dup := seen[sc.Name]; dup {
			return fmt.Errorf("manifest: duplicate scenario name %q", sc.Name)
		}
		seen[sc.Name] = struct{}{}
		if len([]rune(sc.Description)) > maxScenarioDescRunes {
			return fmt.Errorf("manifest: scenario %d: description exceeds %d chars", n, maxScenarioDescRunes)
		}
		if len(sc.TechContext) > maxScenarioContextBytes {
			return fmt.Errorf("manifest: scenario %d: tech_context exceeds %d bytes", n, maxScenarioContextBytes)
		}
		if len(sc.Steps) == 0 {
			return fmt.Errorf("manifest: scenario %d: at least one step is required", n)
		}
		if len(sc.Steps) > maxScenarioSteps {
			return fmt.Errorf("manifest: scenario %d: more than %d steps", n, maxScenarioSteps)
		}
		for j, st := range sc.Steps {
			if strings.TrimSpace(st.Title) == "" {
				return fmt.Errorf("manifest: scenario %d step %d: title is required", n, j+1)
			}
			if len([]rune(st.Title)) > maxScenarioTitleRunes {
				return fmt.Errorf("manifest: scenario %d step %d: title exceeds %d chars", n, j+1, maxScenarioTitleRunes)
			}
			if len(st.Detail) > maxScenarioDetailBytes {
				return fmt.Errorf("manifest: scenario %d step %d: detail exceeds %d bytes", n, j+1, maxScenarioDetailBytes)
			}
		}
	}
	return nil
}

func validateSource(s Source) error {
	switch s.Language {
	case "go-tinygo":
		if s.Toolchain == "" {
			return fmt.Errorf("manifest: source.toolchain is required for language go-tinygo")
		}
		if !toolchainRe.MatchString(s.Toolchain) {
			return fmt.Errorf("manifest: source.toolchain %q invalid (allowed: letters, digits, . _ -)", s.Toolchain)
		}
	case "oci-image":
		if s.OCIImage == "" {
			return fmt.Errorf("manifest: source.oci_image is required for language oci-image")
		}
		if s.OCIDigest == "" {
			return fmt.Errorf("manifest: source.oci_digest is required for language oci-image")
		}
		if !ociDigestRe.MatchString(s.OCIDigest) {
			return fmt.Errorf("manifest: source.oci_digest %q invalid (want optional sha256: prefix + 64 hex)", s.OCIDigest)
		}
	case "markdown":
		// markdown bundles ship .md files in source.zip; no toolchain/oci fields.
		return nil
	default:
		return fmt.Errorf("manifest: source.language %q invalid (want go-tinygo|oci-image|markdown)", s.Language)
	}
	return nil
}

func validateRuntime(r Runtime) error {
	switch r.Kind {
	case "wasm-per-call":
		// The 4096 MB cap is a wazero (wasm) constraint (§8.1); it does not
		// apply to container-long-running, whose memory is bounded by Docker.
		if r.Quotas.MemoryMB > maxMemoryMB {
			return fmt.Errorf("manifest: runtime.quotas.memory_mb %d exceeds wasm limit %d", r.Quotas.MemoryMB, maxMemoryMB)
		}
	case "container-long-running":
		if r.IdleTimeoutS == nil || *r.IdleTimeoutS <= 0 {
			return fmt.Errorf("manifest: runtime.idle_timeout_s is required and must be > 0 for container-long-running")
		}
	case "prompt":
		// markdown skills do not execute; quotas/ttl are not applicable.
		return nil
	default:
		return fmt.Errorf("manifest: runtime.kind %q invalid (want wasm-per-call|container-long-running|prompt)", r.Kind)
	}

	if r.MaxTokenTTLS != nil && *r.MaxTokenTTLS <= 0 {
		return fmt.Errorf("manifest: runtime.max_token_ttl_s must be > 0 when set (use null for unbounded)")
	}

	if r.Quotas.TimeoutS <= 0 {
		return fmt.Errorf("manifest: runtime.quotas.timeout_s is required and must be > 0")
	}
	if r.Quotas.TimeoutS > maxTimeoutS {
		return fmt.Errorf("manifest: runtime.quotas.timeout_s must be <= %d", maxTimeoutS)
	}
	if r.Quotas.InteractionTimeoutS > maxInteractionTimeoutS {
		return fmt.Errorf("manifest: runtime.quotas.interaction_timeout_s must be <= %d", maxInteractionTimeoutS)
	}
	if r.Quotas.InteractionTimeoutS < 0 {
		return fmt.Errorf("manifest: runtime.quotas.interaction_timeout_s must be >= 0")
	}
	if r.Quotas.MemoryMB <= 0 {
		return fmt.Errorf("manifest: runtime.quotas.memory_mb is required and must be > 0")
	}
	if r.Quotas.CPUMs <= 0 {
		return fmt.Errorf("manifest: runtime.quotas.cpu_ms is required and must be > 0 (reserved in Phase 1)")
	}
	if r.Quotas.StoreTotalMB < 0 {
		return fmt.Errorf("manifest: runtime.quotas.store_total_mb must be >= 0")
	}
	if r.Quotas.StoreMaxCount < 0 {
		return fmt.Errorf("manifest: runtime.quotas.store_max_count must be >= 0")
	}
	return nil
}

func validateTool(t Tool) error {
	if t.ID == "" {
		return fmt.Errorf("manifest: tool.id is required")
	}
	for _, c := range t.CapabilitiesRequired {
		if c.Name == "" {
			return fmt.Errorf("manifest: tool %q has a capability with empty name", t.ID)
		}
		if !validCapabilityName(c.Name) {
			return fmt.Errorf("manifest: tool %q has unknown capability %q (want %s)", t.ID, c.Name, baseCapabilityHint)
		}
		if c.Name == "artifact" {
			if _, _, err := ArtifactFetchPolicy(c.Config); err != nil {
				return fmt.Errorf("manifest: tool %q: %w", t.ID, err)
			}
		}
		if c.Name == "http" {
			if err := validateHTTPCapability(t.ID, c); err != nil {
				return err
			}
		}
		if _, ok := davConnRequiredParams[c.Name]; ok {
			if err := validateConnFromCapability(t.ID, c); err != nil {
				return err
			}
		}
		if c.Name == "kv" {
			if err := validateKVCapability(t.ID, c); err != nil {
				return err
			}
		}
		if c.Name == "webhook_inbox" && len(c.Config) != 0 {
			return fmt.Errorf("manifest: tool %q webhook_inbox does not accept config", t.ID)
		}
		if c.Name == "mcp" {
			if _, err := ParseMCPCapabilityConfig(c.Config); err != nil {
				return fmt.Errorf("manifest: tool %q: %w", t.ID, err)
			}
		}
		// The reconnaissance capabilities take their target from the guest's
		// arguments and read nothing from the manifest, so config is refused
		// rather than ignored: silence would let a misspelled mcp block, or an
		// allow_hosts list the author believes restricts the probe, pass
		// validation.
		if probeCapabilities[c.Name] && len(c.Config) != 0 {
			return fmt.Errorf("manifest: tool %q %s does not accept config", t.ID, c.Name)
		}
	}
	return nil
}

// MCP auth kinds. A tool's config names exactly one of them; the provider maps
// each to a token source.
const (
	MCPAuthNone   = "none"
	MCPAuthBearer = "bearer"
	MCPAuthOAuth  = "oauth"
)

// MCPSlotScopeKey is the per-invoke key under which the capability resolver
// puts the manifest-declared scope of the slot named in auth.secret. The mcp
// provider reads the slot from the secret backend, which requires that scope
// and never sees the manifest. It is written by the host only.
const MCPSlotScopeKey = "__slot_scope"

// MCPAuth is the parsed auth block of an mcp capability config. OAuth uses a
// fixed Provider or a Connection whose internal Provider is mcp_<connection>.
type MCPAuth struct {
	Kind       string
	Secret     string
	Provider   string
	Connection string
}

// MCPCapabilityConfig is the parsed per-tool config of the mcp capability. It
// is the single parser shared by manifest validation and the host provider, so
// what a registry accepted is exactly what the transport enforces.
// See docs/plans/2026-09-18-mcp-open-capability-design.md — "1. Форма конфига".
type MCPCapabilityConfig struct {
	// Endpoint is the normalized HTTPS URL of the remote MCP server. Dynamic
	// OAuth grants bind it separately from a resource that may cover a parent path.
	Endpoint string
	// ProtocolVersion is an optional Streamable HTTP version offered at
	// initialize. Empty leaves the SDK's default unchanged.
	ProtocolVersion string
	// Auth names the token source of every request sent to Endpoint.
	Auth MCPAuth
	// Tools is the allowlist of remote tool names a guest may call. It is empty
	// for a tool that only lists the remote tool set; a tool that calls without
	// an allowlist fails closed at runtime with mcp_tool_not_allowed.
	Tools []string
}

var (
	mcpOAuthProviderRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	mcpOAuthConnectionRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,53}$`)
	// mcpToolNameRe follows the MCP tool-name alphabet (letters, digits, _ - .).
	mcpToolNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

// ParseMCPCapabilityConfig validates and normalizes an mcp capability config:
// an HTTPS endpoint, an auth block naming the token source, an optional
// protocol version and an optional allowlist of tool names. Unknown keys are
// refused so a manifest cannot smuggle transport options (headers, alternative
// URLs) past the validator.
func ParseMCPCapabilityConfig(cfg map[string]any) (MCPCapabilityConfig, error) {
	for key := range cfg {
		switch key {
		case "endpoint", "auth", "tools", "protocol_version":
		case MCPSlotScopeKey:
			// Host-injected per-invoke value, not an authoring key: the
			// resolver adds the manifest-declared scope of auth.secret here and
			// overwrites whatever a manifest declared, so the parser reads the
			// same config both at submission and at invoke.
		default:
			return MCPCapabilityConfig{}, fmt.Errorf("mcp config has unknown key %q (want endpoint, auth, tools, protocol_version)", key)
		}
	}
	var protocolVersion string
	if raw, present := cfg["protocol_version"]; present {
		protocolVersion, _ = raw.(string)
		switch protocolVersion {
		case "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			return MCPCapabilityConfig{}, fmt.Errorf("mcp config protocol_version must be 2025-03-26, 2025-06-18, or 2025-11-25")
		}
	}
	rawEndpoint, _ := cfg["endpoint"].(string)
	endpoint, err := NormalizeMCPEndpoint(rawEndpoint)
	if err != nil {
		return MCPCapabilityConfig{}, err
	}
	auth, err := parseMCPAuth(cfg["auth"])
	if err != nil {
		return MCPCapabilityConfig{}, err
	}
	tools, err := parseMCPTools(cfg["tools"])
	if err != nil {
		return MCPCapabilityConfig{}, err
	}
	return MCPCapabilityConfig{Endpoint: endpoint, ProtocolVersion: protocolVersion, Auth: auth, Tools: tools}, nil
}

// parseMCPAuth reads the auth block. Each kind accepts exactly the keys it
// uses, so a config cannot carry a credential the chosen kind ignores. Slots
// the platform manages itself (oauth_*, vpn_*) are refused here: the secret
// backend would reject them as reserved anyway, and a submit-time error names
// the problem while a runtime one does not.
func parseMCPAuth(raw any) (MCPAuth, error) {
	block, ok := raw.(map[string]any)
	if !ok {
		return MCPAuth{}, fmt.Errorf("mcp config requires an auth block with a kind (none, bearer, oauth)")
	}
	for key := range block {
		switch key {
		case "kind", "secret", "provider", "connection":
		default:
			return MCPAuth{}, fmt.Errorf("mcp auth has unknown key %q (want kind, secret, provider, connection)", key)
		}
	}
	kind, _ := block["kind"].(string)
	secret, _ := block["secret"].(string)
	provider, _ := block["provider"].(string)
	connection, _ := block["connection"].(string)
	_, hasProvider := block["provider"]
	_, hasConnection := block["connection"]
	switch kind {
	case MCPAuthNone:
		if secret != "" || provider != "" || hasConnection {
			return MCPAuth{}, fmt.Errorf("mcp auth kind none takes neither secret, provider nor connection")
		}
		return MCPAuth{Kind: MCPAuthNone}, nil
	case MCPAuthBearer:
		if provider != "" || hasConnection {
			return MCPAuth{}, fmt.Errorf("mcp auth kind bearer takes no provider or connection")
		}
		// auth.secret names a slot the bundle declares, so it is measured by the
		// slot grammar of the secret backend itself (settingsNameRe). A stricter
		// alphabet here would refuse a legally declared slot — "1c_token" and
		// any other name starting with a digit — with a misleading message.
		if !settingsNameRe.MatchString(secret) {
			return MCPAuth{}, fmt.Errorf("mcp auth kind bearer requires secret naming a declared secret slot")
		}
		if strings.HasPrefix(secret, "oauth_") || strings.HasPrefix(secret, "vpn_") {
			return MCPAuth{}, fmt.Errorf("mcp auth secret %q names a platform-managed slot", secret)
		}
		return MCPAuth{Kind: MCPAuthBearer, Secret: secret}, nil
	case MCPAuthOAuth:
		if secret != "" {
			return MCPAuth{}, fmt.Errorf("mcp auth kind oauth takes no secret")
		}
		if hasProvider == hasConnection {
			return MCPAuth{}, fmt.Errorf("mcp auth kind oauth requires exactly one of provider or connection")
		}
		if hasConnection {
			if !mcpOAuthConnectionRe.MatchString(connection) {
				return MCPAuth{}, fmt.Errorf("mcp auth connection invalid (grammar [a-z][a-z0-9_]{0,53})")
			}
			return MCPAuth{Kind: MCPAuthOAuth, Provider: "mcp_" + connection, Connection: connection}, nil
		}
		if !mcpOAuthProviderRe.MatchString(provider) {
			return MCPAuth{}, fmt.Errorf("mcp auth kind oauth requires provider naming a platform OAuth provider id")
		}
		if strings.HasPrefix(provider, "mcp_") {
			return MCPAuth{}, fmt.Errorf("mcp auth provider namespace mcp_ is reserved for auth.connection")
		}
		return MCPAuth{Kind: MCPAuthOAuth, Provider: provider}, nil
	default:
		return MCPAuth{}, fmt.Errorf("mcp auth kind must be one of none, bearer, oauth")
	}
}

// parseMCPTools reads the optional allowlist. An absent list belongs to a tool
// that only lists the remote tool set; a present one names distinct tools of
// the MCP alphabet and is never empty.
func parseMCPTools(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	tools, ok := toStringSlice(raw)
	if !ok || len(tools) == 0 {
		return nil, fmt.Errorf("mcp tools, when present, must be a non-empty list of tool names")
	}
	seen := make(map[string]struct{}, len(tools))
	for _, name := range tools {
		if !mcpToolNameRe.MatchString(name) {
			return nil, fmt.Errorf("mcp tool name %q invalid (1-128 letters, digits, _ - .)", name)
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("mcp tools list has duplicate %q", name)
		}
		seen[name] = struct{}{}
	}
	return slices.Clone(tools), nil
}

// NormalizeMCPEndpoint returns the canonical form of an MCP endpoint URL used
// both as the dial target and as the OAuth resource identity: https only,
// lowercase DNS host, default port dropped, empty path as "/", and no
// credentials, query or fragment. Two URLs name the same resource only when
// their normalized forms are equal.
func NormalizeMCPEndpoint(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", fmt.Errorf("mcp endpoint is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("mcp endpoint is not a valid URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("mcp endpoint must use https")
	}
	if u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", fmt.Errorf("mcp endpoint must not carry credentials, a query or a fragment")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.HasSuffix(host, ".") || net.ParseIP(host) != nil {
		return "", fmt.Errorf("mcp endpoint host must be a DNS name")
	}
	authority := host
	if port := u.Port(); port != "" && port != "443" {
		authority = net.JoinHostPort(host, port)
	}
	endpointPath := u.EscapedPath()
	if endpointPath == "" {
		endpointPath = "/"
	}
	return "https://" + authority + endpointPath, nil
}

// validCapabilityName reports whether name is a known base capability (design §5.2,
// ADR-079). The iskra.* namespace is retired; only names in baseCapabilities are valid.
func validCapabilityName(name string) bool {
	_, ok := baseCapabilities[name]
	return ok
}

// validateSourceRuntimeConsistency enforces the language/runtime pairing:
// go-tinygo runs as wasm-per-call, oci-image as container-long-running,
// markdown runs as prompt.
func validateSourceRuntimeConsistency(s Source, r Runtime) error {
	switch s.Language {
	case "go-tinygo":
		if r.Kind != "wasm-per-call" {
			return fmt.Errorf("manifest: language go-tinygo requires runtime.kind wasm-per-call, got %q", r.Kind)
		}
	case "oci-image":
		if r.Kind != "container-long-running" {
			return fmt.Errorf("manifest: language oci-image requires runtime.kind container-long-running, got %q", r.Kind)
		}
	case "markdown":
		if r.Kind != "prompt" {
			return fmt.Errorf("manifest: language markdown requires runtime.kind prompt, got %q", r.Kind)
		}
	}
	return nil
}

// validateHTTPCapability checks one tool's http config LOCALLY. Egress modes:
// a static allowlist (allow_hosts and/or allow_host_suffixes), OR via_vpn
// (tunnel), OR hosts_from_secrets (allowlist derived from provisioned
// connection secrets; see 2026-07-15-onec-universal-skill-design.md), OR
// hosts_from_params (allowlist derived from a string-typed settings param;
// see 2026-07-17-skill-settings-groups-design.md). via_vpn, hosts_from_secrets
// and hosts_from_params are each mutually exclusive with every other mode;
// allow_hosts and allow_host_suffixes may combine. allow_host_suffixes are
// domain suffixes matched on a dot boundary by the provider; each suffix must
// be lowercase, at least two labels, and contain no wildcard/port/path
// characters (see 2026-07-15-amocrm-skill-design.md). The slot/param-level
// cross-checks run at Validate level (validateVPNSlots /
// validateHostsFromSecretsSlots / validateHostsFromParamsRefs) where
// m.Secrets/m.Settings are visible.
func validateHTTPCapability(toolID string, c Capability) error {
	if raw, configured := c.Config["timeout_s"]; configured {
		if _, ok := HTTPCapabilityTimeoutSeconds(raw); !ok {
			return fmt.Errorf("manifest: tool %q http timeout_s must be an integer in [1, %d]", toolID, MaxHTTPCapabilityTimeoutS)
		}
	}
	viaVPN, _ := c.Config["via_vpn"].(bool)
	_, hasHosts := c.Config["allow_hosts"]
	_, hasSuffixes := c.Config["allow_host_suffixes"]
	_, hasFromSecrets := c.Config["hosts_from_secrets"]
	_, hasFromParams := c.Config["hosts_from_params"]
	if viaVPN && (hasHosts || hasSuffixes || hasFromSecrets || hasFromParams) {
		return fmt.Errorf("manifest: tool %q http: via_vpn is mutually exclusive with other egress modes", toolID)
	}
	if viaVPN {
		slot, _ := c.Config["vpn_slot"].(string)
		if slot == "" {
			return fmt.Errorf("manifest: tool %q http with via_vpn requires vpn_slot referencing a vpn_ secret", toolID)
		}
		return nil
	}
	if hasFromSecrets && (hasHosts || hasSuffixes || hasFromParams) {
		return fmt.Errorf("manifest: tool %q http: hosts_from_secrets is mutually exclusive with static allowlists", toolID)
	}
	if hasFromSecrets {
		// The upstream host is chosen by the end user (secret value); identity
		// headers must never be stamped onto such a host.
		if fwd, _ := c.Config["forward_identity"].(bool); fwd {
			return fmt.Errorf("manifest: tool %q http: forward_identity is not allowed with hosts_from_secrets", toolID)
		}
		slots, ok := toStringSlice(c.Config["hosts_from_secrets"])
		if !ok || len(slots) == 0 {
			return fmt.Errorf("manifest: tool %q http: hosts_from_secrets must be a non-empty list of secret slots", toolID)
		}
		return nil
	}
	if hasFromParams {
		if hasHosts || hasSuffixes || hasFromSecrets {
			return fmt.Errorf("manifest: tool %q http: hosts_from_params is mutually exclusive with other egress modes", toolID)
		}
		if fwd, _ := c.Config["forward_identity"].(bool); fwd {
			return fmt.Errorf("manifest: tool %q http: forward_identity is not allowed with hosts_from_params", toolID)
		}
		refs, ok := toStringSlice(c.Config["hosts_from_params"])
		if !ok || len(refs) == 0 {
			return fmt.Errorf("manifest: tool %q http: hosts_from_params must be a non-empty list of group.param refs", toolID)
		}
		for _, ref := range refs {
			if g, p, found := strings.Cut(ref, "."); !found || g == "" || p == "" {
				return fmt.Errorf("manifest: tool %q http: hosts_from_params ref %q must be group.param", toolID, ref)
			}
		}
		return nil
	}
	hosts, hostsOK := toStringSlice(c.Config["allow_hosts"])
	suffixes, sufOK := toStringSlice(c.Config["allow_host_suffixes"])
	if hasHosts && !hostsOK {
		return fmt.Errorf("manifest: tool %q http capability allow_hosts must be a list of strings", toolID)
	}
	if hasSuffixes && !sufOK {
		return fmt.Errorf("manifest: tool %q http capability allow_host_suffixes must be a list of strings", toolID)
	}
	if len(hosts) == 0 && len(suffixes) == 0 {
		return fmt.Errorf("manifest: tool %q http capability requires non-empty allow_hosts or allow_host_suffixes (anti-SSRF) or via_vpn", toolID)
	}
	for _, h := range hosts {
		if h == "*" {
			return fmt.Errorf("manifest: tool %q http capability allow_hosts must not contain wildcard %q", toolID, h)
		}
	}
	for _, s := range suffixes {
		if err := validateHostSuffix(s); err != nil {
			return fmt.Errorf("manifest: tool %q http capability allow_host_suffixes: %v", toolID, err)
		}
	}
	return nil
}

// validateConnFromCapability checks the per-tool config of a davConnRequiredParams
// capability (email, caldav, exchange, webdav): the conn_from key is mandatory
// and must be a non-empty string naming a settings group (existence and
// capability-specific shape of the group are cross-checked in
// validateDAVConnRefs, which sees the whole manifest). webdav additionally
// accepts allowlist_from — a second, optional group reference naming the
// system-only allowlist of internal hosts, cross-checked in
// validateWebdavAllowlistRefs. Any other key stays unknown for every
// capability, and allowlist_from stays unknown outside webdav: the allowlist
// only relaxes the webdav provider's private-address policy.
func validateConnFromCapability(toolID string, c Capability) error {
	raw, ok := c.Config["conn_from"]
	if !ok {
		return fmt.Errorf("manifest: tool %q %s capability requires conn_from config", toolID, c.Name)
	}
	group, ok := raw.(string)
	if !ok || group == "" {
		return fmt.Errorf("manifest: tool %q %s conn_from must be a non-empty string", toolID, c.Name)
	}
	for k := range c.Config {
		if k == "conn_from" {
			continue
		}
		if k == webdavAllowlistKey && c.Name == "webdav" {
			allowlist, ok := c.Config[k].(string)
			if !ok || allowlist == "" {
				return fmt.Errorf("manifest: tool %q webdav %s must be a non-empty string", toolID, webdavAllowlistKey)
			}
			continue
		}
		return fmt.Errorf("manifest: tool %q %s capability has unknown config key %q", toolID, c.Name, k)
	}
	return nil
}

// validateKVCapability keeps namespace selection host-controlled. An omitted
// config preserves the caller-isolated namespace. Explicit installation and
// session scopes are resolved only from signed JWT extensions.
func validateKVCapability(toolID string, c Capability) error {
	for key := range c.Config {
		if key != "scope" {
			return fmt.Errorf("manifest: tool %q kv capability has unknown config key %q", toolID, key)
		}
	}
	rawScope, configured := c.Config["scope"]
	if !configured {
		return nil
	}
	scope, ok := rawScope.(string)
	if !ok || scope != "installation" && scope != "session" {
		return fmt.Errorf("manifest: tool %q kv capability scope must be \"installation\" or \"session\"", toolID)
	}
	return nil
}

// validateKVScopeConsistency requires every tool of a bundle to select the SAME
// kv namespace. The scope is resolved per tool from its own capability config,
// so a bundle where one tool declares scope: installation and another omits it
// silently gets two disjoint namespaces: the tool that writes the state and the
// tool that reads it never see each other, with no error anywhere. The per-tool
// shape is already checked by validateKVCapability; only agreement is left.
func validateKVScopeConsistency(m *Manifest) error {
	var firstScope, firstTool string
	seen := false
	for _, t := range m.Tools {
		for _, c := range t.CapabilitiesRequired {
			if c.Name != "kv" {
				continue
			}
			scope, _ := c.Config["scope"].(string)
			if !seen {
				firstScope, firstTool, seen = scope, t.ID, true
				continue
			}
			if scope != firstScope {
				return fmt.Errorf("manifest: kv scope must be identical in every tool of a bundle, but tool %q declares %s and tool %q declares %s",
					firstTool, kvScopeLabel(firstScope), t.ID, kvScopeLabel(scope))
			}
		}
	}
	return nil
}

// kvScopeLabel names a kv scope for an error message; the omitted config is the
// default caller-isolated namespace and has no spelling of its own.
func kvScopeLabel(scope string) string {
	if scope == "" {
		return "the default caller scope"
	}
	return fmt.Sprintf("scope %q", scope)
}

// validateHostSuffix enforces the suffix grammar: lowercase registrable-domain
// shape with at least two labels, so a manifest cannot claim an entire TLD or
// smuggle wildcard/port characters.
func validateHostSuffix(s string) error {
	if s == "" {
		return fmt.Errorf("empty suffix")
	}
	if strings.ToLower(s) != s {
		return fmt.Errorf("suffix %q must be lowercase", s)
	}
	if strings.ContainsAny(s, "*:/ ") {
		return fmt.Errorf("suffix %q must not contain wildcard, port or path characters", s)
	}
	// ASCII LDH only: a non-ASCII suffix (e.g. a Cyrillic homoglyph of a brand
	// domain) would never match the punycode form real DNS resolves, so it is a
	// silent-footgun grant that matches nothing — reject it outright.
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.':
		default:
			return fmt.Errorf("suffix %q must contain only lowercase ASCII letters, digits, hyphens and dots", s)
		}
	}
	if strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") || strings.HasPrefix(s, "-") {
		return fmt.Errorf("suffix %q must not have leading/trailing dot or leading hyphen", s)
	}
	if !strings.Contains(s, ".") {
		return fmt.Errorf("suffix %q must contain at least two labels", s)
	}
	return nil
}

// HTTPCapabilityTimeoutSeconds parses a timeout_s config value (accepting the
// numeric types a JSON/YAML decode may produce) and reports whether it is a
// whole number within [1, MaxHTTPCapabilityTimeoutS]. Shared with the runtime
// capability resolver so validation and enforcement stay in lockstep.
func HTTPCapabilityTimeoutSeconds(raw any) (int, bool) {
	switch value := raw.(type) {
	case int:
		return value, value >= 1 && value <= MaxHTTPCapabilityTimeoutS
	case int64:
		return int(value), value >= 1 && value <= MaxHTTPCapabilityTimeoutS
	case float64:
		if value < 1 || value > MaxHTTPCapabilityTimeoutS || value != float64(int(value)) {
			return 0, false
		}
		return int(value), true
	default:
		return 0, false
	}
}

func validateACL(a ACL) error {
	if a.ExposureScope != "project" && a.ProjectID != "" {
		return fmt.Errorf("manifest: acl.project_id requires exposure_scope project")
	}
	switch a.ExposureScope {
	case "instance":
	case "tenant":
		if a.TenantID == "" {
			return fmt.Errorf("manifest: acl.tenant_id is required for exposure_scope tenant")
		}
	case "principal":
		if a.PrincipalID == "" {
			return fmt.Errorf("manifest: acl.principal_id is required for exposure_scope principal")
		}
	case "project":
		id, err := uuid.Parse(a.ProjectID)
		if err != nil || id == uuid.Nil || id.String() != a.ProjectID {
			return fmt.Errorf("manifest: acl.project_id must be a canonical nonzero UUID for exposure_scope project")
		}
		if a.TenantID != "" || a.PrincipalID != "" {
			return fmt.Errorf("manifest: project ACL carries project_id only")
		}
	default:
		return fmt.Errorf("manifest: acl.exposure_scope %q invalid (want instance|tenant|principal|project)", a.ExposureScope)
	}
	return nil
}

var projectSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// validateProjectInstruction reserves project identities for fixed text
// instructions. Ordinary scopes retain their existing authoring forms.
func validateProjectInstruction(m *Manifest) error {
	if m.ACL.ExposureScope != "project" {
		return nil
	}
	prefix := "s." + m.ACL.ProjectID + "."
	if !strings.HasPrefix(m.Bundle, prefix) || !projectSlugRe.MatchString(strings.TrimPrefix(m.Bundle, prefix)) {
		return fmt.Errorf("manifest: project bundle must use s.<project_id>.<slug> namespace")
	}
	if m.Source.Language != "markdown" || m.Runtime.Kind != "prompt" ||
		m.Source.Toolchain != "" || m.Source.OCIImage != "" || m.Source.OCIDigest != "" {
		return fmt.Errorf("manifest: project instruction requires markdown source and prompt runtime")
	}
	if len(m.Tools) != 1 || m.Tools[0].BodyFile != "skill.md" || len(m.Tools[0].CapabilitiesRequired) != 0 {
		return fmt.Errorf("manifest: project instruction requires one capability-free tool with body_file skill.md")
	}
	if len(m.Secrets) != 0 || len(m.Settings) != 0 || m.Background != nil || m.Launch != nil {
		return fmt.Errorf("manifest: project instruction supports only fixed text, without secrets, settings, background or launch")
	}
	return nil
}

// toStringSlice accepts []string or []any (YAML decodes lists as []any).
func toStringSlice(v any) ([]string, bool) {
	switch xs := v.(type) {
	case []string:
		return xs, true
	case []any:
		out := make([]string, 0, len(xs))
		for _, e := range xs {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	default:
		return nil, false
	}
}
