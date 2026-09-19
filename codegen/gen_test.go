package codegen

import (
	"bytes"
	"flag"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"github.com/iskradevs/skillsdk/manifest"
)

var update = flag.Bool("update", false, "update golden files")

func manifestWith(caps ...string) manifest.Manifest {
	tool := manifest.Tool{ID: "t"}
	for _, c := range caps {
		tool.CapabilitiesRequired = append(tool.CapabilitiesRequired, manifest.Capability{Name: c})
	}
	return manifest.Manifest{Tools: []manifest.Tool{tool}}
}

// marketCaps / statusCaps are the storefront and submission-status capabilities
// of the chat skill-management surface: skill-god declares all of them, so the
// generated sections must also compile as one package (no duplicate type names).
var (
	marketCaps = []string{
		"market_search", "market_detail", "market_install", "market_uninstall",
		"market_update_pin", "market_set_groups", "market_publish",
		"market_cancel_publish", "market_delist", "market_author_status",
	}
	statusCaps = []string{"list_submissions", "cancel_submission", "hide_submission", "build_status"}
)

// emailOnlyManifest builds a tool requiring only email (with a realistic
// conn_from config, mirroring how a real mailbox skill declares it). Generate
// never validates capability config (that's manifest.Validate's job), so the
// config value itself does not affect the generated output.
func emailOnlyManifest() manifest.Manifest {
	m := manifestWith("email")
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"conn_from": "mail"}
	return m
}

// caldavOnlyManifest builds a tool requiring only caldav, with a conn_from
// group name matching the settings group used by manifest.Validate's caldav
// tests and the future calendar skill manifest. Generate never validates
// capability config (that's manifest.Validate's job), so the config value
// itself does not affect the generated output.
func caldavOnlyManifest() manifest.Manifest {
	m := manifestWith("caldav")
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"conn_from": "calendar_conn"}
	return m
}

// exchangeOnlyManifest builds a tool requiring only exchange, with a conn_from
// group name matching the settings group used by manifest.Validate's exchange
// tests. Generate never validates capability config (that's manifest.Validate's
// job), so the config value itself does not affect the generated output.
func exchangeOnlyManifest() manifest.Manifest {
	m := manifestWith("exchange")
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"conn_from": "exchange"}
	return m
}

// webdavOnlyManifest builds a tool requiring only webdav, with the conn_from
// group name used by manifest.Validate's webdav tests and the webdav-disk
// bundle. Generate never validates capability config (that's manifest.Validate's
// job), so neither the config value nor the optional allowlist_from key affects
// the generated output.
func webdavOnlyManifest() manifest.Manifest {
	m := manifestWith("webdav")
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"conn_from": "webdav_conn"}
	return m
}

func TestGenerate_Golden(t *testing.T) {
	cases := []struct {
		name string
		m    manifest.Manifest
	}{
		{"all_caps", manifestWith("http", "kv", "log", "now", "random", "oauth")},
		{"zero_caps", manifestWith()},
		{"now_only", manifestWith("now")},
		{"sleep_only", manifestWith("sleep")},
		{"progress_only", manifestWith("progress")},
		{"store_only", manifestWith("store")},
		{"secret_only", manifestWith("secret")},
		{"oauth_only", manifestWith("oauth")},
		{"artifact_only", manifestWith("artifact")},
		{"settings_only", manifestWith("settings")},
		{"open_secrets_ui_only", manifestWith("open_secrets_ui")},
		{"describe_skill_config_only", manifestWith("describe_skill_config")},
		{"set_skill_config_only", manifestWith("set_skill_config")},
		{"run_files_only", manifestWith("run_files")},
		{"internal_system_caps", manifestWith("session_file", "usage")},
		{"request_input_only", manifestWith("request_input")},
		{"webhook_inbox_only", manifestWith("webhook_inbox")},
		{"manage_caps", manifestWith("list_skills", "set_skill_mode", "delete_skill", "read_skill", "update_skill", "move_skill_to_org")},
		{"author_caps", manifestWith("author_init", "submit_skill_source")},
		{"market_caps", manifestWith(marketCaps...)},
		{"status_caps", manifestWith(statusCaps...)},
		{"email_only", emailOnlyManifest()},
		{"caldav_only", caldavOnlyManifest()},
		{"carddav_only", manifestWith("carddav")},
		{"exchange_only", exchangeOnlyManifest()},
		{"webdav_only", webdavOnlyManifest()},
		{"mcp_only", manifestWith("mcp")},
		{"mcp_probe_only", manifestWith("mcp_probe")},
		{"http_probe_only", manifestWith("http_probe")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Generate(tc.m, "main")
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			golden := filepath.Join("testdata", "golden", tc.name+".go.golden")
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("read golden (run with -update first): %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("golden mismatch for %s (run -update to refresh):\n--- got ---\n%s", tc.name, got)
			}
			assertGeneratedCompiles(t, got)
		})
	}
}

func TestCodegen_WebhookInboxWrapper(t *testing.T) {
	out, err := Generate(manifestWith("webhook_inbox"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{
		"type WebhookInboxEvent struct",
		`More   bool                ` + "`json:\"more,omitempty\"`",
		"func WebhookInboxProvision(",
		"func WebhookInboxPull(",
		"func WebhookInboxAck(",
		"func WebhookInboxAuthorizeDelete(",
		"func WebhookInboxDelete(",
		`capInvoke("webhook_inbox"`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated webhook_inbox SDK missing %q:\n%s", want, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_RunFileReadChunkWrapper(t *testing.T) {
	out, err := Generate(manifestWith("run_files"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{
		"type RunFileChunk struct",
		"Data           []byte",
		"TotalSize      int64",
		"ChecksumSHA256 string",
		"func RunFileReadChunk(path, checksum string, offset int64, limit int) (RunFileChunk, error)",
		`Op: "read_chunk"`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated run_files SDK missing %q:\n%s", want, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

// TestCodegen_WebdavWrapper pins the guest-facing surface of the webdav
// section: the argument envelope, the raw-op entry point and the two byte
// helpers that keep base64 out of the skill's own code.
func TestCodegen_WebdavWrapper(t *testing.T) {
	out, err := Generate(webdavOnlyManifest(), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{
		"type WebdavArgs struct",
		"type WebdavEntry struct",
		"func Webdav(",
		"func WebdavPutBytes(",
		"func WebdavGetBytes(",
		`capInvoke("webdav"`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated webdav SDK missing %q:\n%s", want, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_ExchangeWrapper(t *testing.T) {
	m := manifestWith("exchange")
	m.Tools[0].CapabilitiesRequired[0].Config = map[string]any{"conn_from": "exchange"}
	out, err := Generate(m, "main")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{
		"type ExchangeArgs struct",
		"func Exchange(args ExchangeArgs) (json.RawMessage, error)",
		`capInvoke("exchange", payload)`,
		`json:"in_reply_to_id,omitempty"`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Fatalf("generated SDK does not contain %q", want)
		}
	}
}

// TestCodegen_MCPAndProbeCapsCompileTogether: a trusted bundle may declare both
// the mcp transport and the mcp_probe reconnaissance, and each capability
// section declares its own types — so the two sections must not collide on a
// type name. Only a bundle declaring both would find that out.
func TestCodegen_MCPAndProbeCapsCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith("mcp", "mcp_probe"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	assertGeneratedCompiles(t, out)
}

// TestCodegen_ProbeCapsCompileAlongsideTheirTransports: nothing stops a trusted
// bundle from declaring both probes next to the transports they scout for, so
// all four sections can land in one generated file. Sections are concatenated
// verbatim before format.Source, which only parses: a type name reused across
// two of them generates cleanly and then fails the guest build. Only a manifest
// declaring all four finds that out.
func TestCodegen_ProbeCapsCompileAlongsideTheirTransports(t *testing.T) {
	out, err := Generate(manifestWith("http", "http_probe", "mcp", "mcp_probe"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	assertGeneratedCompiles(t, out)
}

func TestGenerate_Deterministic(t *testing.T) {
	m := manifestWith("random", "http", "now", "kv", "log")
	a, err := Generate(m, "main")
	if err != nil {
		t.Fatalf("generate a: %v", err)
	}
	b, err := Generate(m, "main")
	if err != nil {
		t.Fatalf("generate b: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("generation is not deterministic")
	}
}

func TestGenerate_UnknownCapFailsFast(t *testing.T) {
	if _, err := Generate(manifestWith("bogus"), "main"); err == nil {
		t.Fatal("want error for unknown capability")
	}
}

func TestCodegen_ShowViewWrapper(t *testing.T) {
	out, err := Generate(manifestWith("show_view"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func ShowView(")) {
		t.Errorf("generated guest missing ShowView wrapper:\n%s", out)
	}
	if !bytes.Contains(out, []byte(`capInvoke("show_view"`)) {
		t.Errorf("ShowView must call capInvoke(\"show_view\"):\n%s", out)
	}
	for _, want := range []string{
		"Show-view component types: text, table, keyvalue, list, badge, divider, link, document_viewer.",
		"type ShowViewViewerPage struct",
		`FileRef string  ` + "`json:\"file_ref\"`",
		`W       float64 ` + "`json:\"w\"`",
		`H       float64 ` + "`json:\"h\"`",
		"type ShowViewViewerBBox struct",
		`X0 float64 ` + "`json:\"x0\"`",
		`Y0 float64 ` + "`json:\"y0\"`",
		`X1 float64 ` + "`json:\"x1\"`",
		`Y1 float64 ` + "`json:\"y1\"`",
		"type ShowViewViewerRegion struct",
		`ID       string             ` + "`json:\"id\"`",
		`Page     int                ` + "`json:\"page\"`",
		`BBox     ShowViewViewerBBox ` + "`json:\"bbox\"`",
		`Severity string             ` + "`json:\"severity\"`",
		`FieldRef string             ` + "`json:\"field_ref,omitempty\"`",
		`Tooltip  string             ` + "`json:\"tooltip,omitempty\"`",
		`Pages   []ShowViewViewerPage   ` + "`json:\"pages,omitempty\"`",
		`Regions []ShowViewViewerRegion ` + "`json:\"regions,omitempty\"`",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated guest missing show_view document viewer API %q:\n%s", want, out)
		}
	}
}

func TestCodegen_ShowViewStandaloneCompiles(t *testing.T) {
	out, err := Generate(manifestWith("show_view"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if bytes.Contains(out, []byte("RequestInput")) {
		t.Errorf("show_view-only generated code must not reference RequestInput types:\n%s", out)
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_ViewWrappersCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith("show_view", "request_input"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{"type ShowViewViewerPage struct", "type RequestInputViewerPage struct"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("combined generated SDK missing %q:\n%s", want, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_RequestInputWrapper(t *testing.T) {
	out, err := Generate(manifestWith("request_input"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func RequestInput(")) {
		t.Errorf("generated guest missing RequestInput wrapper:\n%s", out)
	}
	if !bytes.Contains(out, []byte(`capInvoke("request_input"`)) {
		t.Errorf("RequestInput must call capInvoke(\"request_input\"):\n%s", out)
	}
	for _, want := range []string{
		`RequestInputPreviewEmailHTML = "email_html"`,
		"type RequestInputPreview struct",
		"Preview     *RequestInputPreview",
		"SubmitLabel string",
		"type RequestInputViewerPage struct",
		`FileRef string  ` + "`json:\"file_ref\"`",
		"type RequestInputViewerBBox struct",
		"type RequestInputViewerRegion struct",
		`FieldRef string                 ` + "`json:\"field_ref,omitempty\"`",
		`Pages     []RequestInputViewerPage   ` + "`json:\"pages,omitempty\"`",
		`Regions   []RequestInputViewerRegion ` + "`json:\"regions,omitempty\"`",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated guest missing request_input preview API %q:\n%s", want, out)
		}
	}
}

func TestCodegen_RequestInputStandaloneCompiles(t *testing.T) {
	// A request_input-only skill must not reference ShowViewKV (Review C4).
	out, err := Generate(manifestWith("request_input"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if bytes.Contains(out, []byte("ShowViewKV")) {
		t.Errorf("request_input-only generated code must not reference ShowViewKV:\n%s", out)
	}
	assertGeneratedCompiles(t, out)
}

func assertGeneratedCompiles(t *testing.T, src []byte) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "mcphub_gen.go", src, parser.AllErrors)
	if err != nil {
		t.Fatalf("parse generated source: %v", err)
	}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("generated", fset, []*ast.File{file}, nil); err != nil {
		t.Fatalf("type-check generated source: %v", err)
	}
}

func TestCodegen_CreateSkillWrapper(t *testing.T) {
	out, err := Generate(manifestWith("create_skill"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func CreateSkill(")) {
		t.Errorf("generated guest missing CreateSkill wrapper:\n%s", out)
	}
	if !bytes.Contains(out, []byte(`capInvoke("create_skill"`)) {
		t.Errorf("CreateSkill must call capInvoke(\"create_skill\"):\n%s", out)
	}
}

func TestCodegen_SettingsWrapper(t *testing.T) {
	out, err := Generate(manifestWith("settings"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func Settings(")) {
		t.Errorf("generated guest missing Settings wrapper:\n%s", out)
	}
	if !bytes.Contains(out, []byte(`capInvoke("settings"`)) {
		t.Errorf("Settings must call capInvoke(\"settings\"):\n%s", out)
	}
	if !bytes.Contains(out, []byte("if env != nil")) {
		t.Errorf("Settings wrapper must guard typed-nil env:\n%s", out)
	}
}

func TestCodegen_ManageWrappers(t *testing.T) {
	out, err := Generate(manifestWith("list_skills", "set_skill_mode", "delete_skill", "read_skill", "update_skill", "move_skill_to_org"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{"func ListSkills(", "func SetSkillMode(", "func DeleteSkill(", "func ReadSkill(", "func UpdateSkill(", "func MoveSkillToOrg("} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated guest missing %q", want)
		}
	}
	for _, want := range []string{
		"func ListSkills() (ListSkillsResult, error)",
		"Version      string   `json:\"version\"`",
		"CanEdit      bool     `json:\"can_edit\"`",
		"RecentSubmissions []RecentSubmission `json:\"recent_submissions\"`",
		"SubmissionsStatus string             `json:\"submissions_status\"`",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("list_skills wrapper missing %q", want)
		}
	}
}

// TestCodegen_ErrorWrappersGuardEnv is a regression guard against the typed-nil
// interface bug: an error-returning wrapper must not `return env` unguarded,
// because a nil *EnvError returned as an error interface is non-nil, so the
// guest's err.Error() dereferences a nil pointer and traps under tinygo. Every
// error-returning cap wrapper must guard with `if ... env != nil { return env }`.
func TestCodegen_ErrorWrappersGuardEnv(t *testing.T) {
	// Wrappers that discard the payload: the guard is inline in the if-statement.
	resultless := []string{
		"set_skill_mode", "delete_skill",
		"market_uninstall", "market_update_pin",
		"market_cancel_publish", "market_delist", "hide_submission",
	}
	// Wrappers that decode a payload: the guard must follow the capInvoke call
	// before the result is touched.
	withResult := []string{
		"move_skill_to_org",
		"market_search", "market_detail", "market_install", "market_set_groups", "market_publish",
		"market_author_status", "list_submissions", "cancel_submission", "build_status",
		"mcp",
	}
	out, err := Generate(manifestWith(append(append([]string{}, resultless...), withResult...)...), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, capName := range resultless {
		guard := "if _, env := capInvoke(\"" + capName + "\", args); env != nil {"
		if !bytes.Contains(out, []byte(guard)) {
			t.Errorf("%s wrapper must guard typed-nil env, missing %q:\n%s", capName, guard, out)
		}
	}
	for _, capName := range withResult {
		call := []byte("capInvoke(\"" + capName + "\", ")
		i := bytes.Index(out, call)
		if i < 0 {
			t.Errorf("%s wrapper missing a capInvoke call:\n%s", capName, out)
			continue
		}
		tail := out[i:]
		if len(tail) > 200 {
			tail = tail[:200]
		}
		if !bytes.Contains(tail, []byte("if env != nil {")) {
			t.Errorf("%s wrapper must guard typed-nil env right after capInvoke, got:\n%s", capName, tail)
		}
	}
}

func TestCodegen_MarketDetailStandaloneCompiles(t *testing.T) {
	// A market_detail-only skill must carry its own card type: templates never
	// reference types declared by another capability's section.
	out, err := Generate(manifestWith("market_detail"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func MarketDetail(")) {
		t.Errorf("generated guest missing MarketDetail wrapper:\n%s", out)
	}
	if bytes.Contains(out, []byte("MarketCard")) {
		t.Errorf("market_detail-only generated code must not reference the market_search MarketCard type:\n%s", out)
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_SetSkillConfigStandaloneCompiles(t *testing.T) {
	// A set_skill_config-only skill must carry its own ConfiguredScenario type:
	// templates never reference types declared by another capability's section.
	out, err := Generate(manifestWith("set_skill_config"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func SetSkillConfig(")) {
		t.Errorf("generated guest missing SetSkillConfig wrapper:\n%s", out)
	}
	if bytes.Contains(out, []byte("InstalledScenario")) {
		t.Errorf("set_skill_config-only generated code must not reference the market_install InstalledScenario type:\n%s", out)
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_MarketAuthorStatusStandaloneCompiles(t *testing.T) {
	out, err := Generate(manifestWith("market_author_status"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !bytes.Contains(out, []byte("func MarketAuthorStatus(")) {
		t.Errorf("generated guest missing MarketAuthorStatus wrapper:\n%s", out)
	}
	for _, foreign := range []string{"MarketPublishRequest", "MarketCard", "MarketDetailCard"} {
		if bytes.Contains(out, []byte(foreign)) {
			t.Errorf("market_author_status-only generated code must not reference %s (declared by another section):\n%s", foreign, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

// TestCodegen_MarketAndStatusCapsCompileTogether pins the other half of the
// self-containment invariant: duplicated shapes live under distinct type names,
// so the union skill-god declares compiles as one package.
func TestCodegen_MarketAndStatusCapsCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith(append(append([]string{}, marketCaps...), statusCaps...)...), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{
		"func MarketSearch(", "func MarketDetail(", "func MarketInstall(",
		"func MarketUninstall(", "func MarketUpdatePin(", "func MarketSetGroups(",
		"func MarketPublish(", "func MarketCancelPublish(", "func MarketDelist(",
		"func MarketAuthorStatus(", "func ListSubmissions(", "func CancelSubmission(",
		"func BuildStatus(",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("generated guest missing %q:\n%s", want, out)
		}
	}
	assertGeneratedCompiles(t, out)
}

func TestCodegen_InternalSystemWrappersAvoidErrorInterface(t *testing.T) {
	out, err := Generate(manifestWith("session_file", "usage"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, want := range []string{
		"func SessionFileRead(path string) (SessionFile, *EnvError)",
		"func UsagePreflight() *EnvError",
		"func UsageCharge(costUSD, markup, maxCostUSD string) (UsageChargeResult, *EnvError)",
		"func UsageQuoteRUB(costRUB, markup, maxCostRUB string) (UsageQuoteResult, *EnvError)",
		"func UsageChargeRUB(costRUB, markup, maxCostRUB string, quotedBilledTokens int64) (UsageChargeResult, *EnvError)",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("internal wrapper must avoid error interface under TinyGo, missing %q:\n%s", want, out)
		}
	}
	if bytes.Contains(out, []byte("UsageAttempt")) || bytes.Contains(out, []byte("usage_attempt")) {
		t.Errorf("generated SDK must not propagate usage attempts:\n%s", out)
	}
}

func TestCodegen_AuthorWrappers(t *testing.T) {
	out, err := Generate(manifestWith("author_init", "submit_skill_source"), "main")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, sig := range []string{"func AuthorInit(", "func SubmitSkillSource(", "if env != nil"} {
		if !bytes.Contains(out, []byte(sig)) {
			t.Fatalf("нет %q", sig)
		}
	}
}

func TestGenerate_UnionDedupes(t *testing.T) {
	m := manifest.Manifest{Tools: []manifest.Tool{
		{ID: "a", CapabilitiesRequired: []manifest.Capability{{Name: "now"}}},
		{ID: "b", CapabilitiesRequired: []manifest.Capability{{Name: "now"}}},
	}}
	got, err := Generate(m, "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if n := bytes.Count(got, []byte("func Now()")); n != 1 {
		t.Fatalf("Now() emitted %d times, want 1", n)
	}
}
