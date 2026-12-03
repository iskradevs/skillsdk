//go:build !ci_env

package codegen

import (
	"bytes"
	"context"
	"flag"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
	statusCaps = []string{"list_submissions", "cancel_submission", "hide_submission", "build_status", "submission_status"}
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
		{"market_caps", manifestWith(marketCaps...)},
		{"versions_caps", manifestWith("copy_skill", "skill_versions", "read_skill_files")},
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
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func() (WebhookInboxDescribeResult, error) = WebhookInboxDescribe
var _ func(string) (WebhookInboxProvisionResult, error) = WebhookInboxProvision
var _ func(int) (WebhookInboxPullResult, error) = WebhookInboxPull
var _ func([]int64) (WebhookInboxAckResult, error) = WebhookInboxAck
var _ func() error = WebhookInboxAuthorizeDelete
var _ func() error = WebhookInboxDelete
var _ bool = WebhookInboxPullResult{}.More
var _ WebhookInboxEvent
`)
	assertGeneratedJSONNames(t, pkg, "WebhookInboxPullResult", map[string]string{"More": "more"})
}

func TestCodegen_RunFileReadChunkWrapper(t *testing.T) {
	out, err := Generate(manifestWith("run_files"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string, string, int64, int) (RunFileChunk, error) = RunFileReadChunk
var _ []byte = RunFileChunk{}.Data
var _ int64 = RunFileChunk{}.TotalSize
var _ string = RunFileChunk{}.ChecksumSHA256
`)
	assertGeneratedJSONNames(t, pkg, "RunFileChunk", map[string]string{"Data": "data", "TotalSize": "total_size", "ChecksumSHA256": "checksum_sha256"})
}

// TestCodegen_WebdavWrapper pins the guest-facing surface of the webdav
// section: the argument envelope, the raw-op entry point and the two byte
// helpers that keep base64 out of the skill's own code.
func TestCodegen_WebdavWrapper(t *testing.T) {
	out, err := Generate(manifestWith("webdav"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
import "encoding/json"
var _ WebdavArgs
var _ WebdavEntry
var _ func(WebdavArgs) (json.RawMessage, error) = Webdav
var _ func(string, []byte, bool, string) (json.RawMessage, error) = WebdavPutBytes
var _ func(string) (string, []byte, string, error) = WebdavGetBytes
`)
	_ = pkg
}

func TestCodegen_ExchangeWrapper(t *testing.T) {
	out, err := Generate(manifestWith("exchange"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
import "encoding/json"
var _ func(ExchangeArgs) (json.RawMessage, error) = Exchange
var _ string = ExchangeArgs{}.InReplyToID
`)
	assertGeneratedJSONNames(t, pkg, "ExchangeArgs", map[string]string{"InReplyToID": "in_reply_to_id"})
}

// TestCodegen_MCPAndProbeCapsCompileTogether: a trusted bundle may declare both
// the mcp transport and the mcp_probe reconnaissance, and each capability
// section declares its own types — so the two sections must not collide on a
// type name. Only a bundle declaring both would find that out.
func TestCodegen_MCPAndProbeCapsCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith("mcp", "mcp_probe"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(MCPCallArgs) (MCPCallResult, error) = MCPCall
var _ func(MCPProbeArgs) (MCPProbeResult, error) = MCPProbe
`)
	_ = pkg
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
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(HTTPRequest) (HTTPResponse, error) = HTTP
var _ func(HTTPProbeArgs) (HTTPProbeResult, error) = HTTPProbe
var _ func(MCPCallArgs) (MCPCallResult, error) = MCPCall
var _ func(MCPProbeArgs) (MCPProbeResult, error) = MCPProbe
`)
	_ = pkg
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
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(ShowViewSpec) (bool, error) = ShowView
var _ string = ShowViewViewerPage{}.FileRef
var _ float64 = ShowViewViewerPage{}.W
var _ float64 = ShowViewViewerPage{}.H
var _ float64 = ShowViewViewerBBox{}.X0
var _ float64 = ShowViewViewerBBox{}.Y0
var _ float64 = ShowViewViewerBBox{}.X1
var _ float64 = ShowViewViewerBBox{}.Y1
var _ string = ShowViewViewerRegion{}.ID
var _ int = ShowViewViewerRegion{}.Page
var _ ShowViewViewerBBox = ShowViewViewerRegion{}.BBox
var _ string = ShowViewViewerRegion{}.Severity
var _ string = ShowViewViewerRegion{}.FieldRef
var _ string = ShowViewViewerRegion{}.Tooltip
var _ []ShowViewViewerPage = ShowViewComponent{}.Pages
var _ []ShowViewViewerRegion = ShowViewComponent{}.Regions
`)
	assertGeneratedJSONNames(t, pkg, "ShowViewViewerPage", map[string]string{"FileRef": "file_ref", "W": "w", "H": "h"})
	assertGeneratedJSONNames(t, pkg, "ShowViewViewerBBox", map[string]string{"X0": "x0", "Y0": "y0", "X1": "x1", "Y1": "y1"})
	assertGeneratedJSONNames(t, pkg, "ShowViewViewerRegion", map[string]string{"ID": "id", "Page": "page", "BBox": "bbox", "Severity": "severity", "FieldRef": "field_ref", "Tooltip": "tooltip"})
	assertGeneratedJSONNames(t, pkg, "ShowViewComponent", map[string]string{"Pages": "pages", "Regions": "regions"})
}

func TestCodegen_ViewWrappersCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith("show_view", "request_input"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
import "encoding/json"
var _ ShowViewViewerPage
var _ RequestInputViewerPage
var _ func(ShowViewSpec) (bool, error) = ShowView
var _ func(RequestInputSpec) (map[string]json.RawMessage, error) = RequestInput
`)
	_ = pkg
}

func TestCodegen_RequestInputWrapper(t *testing.T) {
	out, err := Generate(manifestWith("request_input"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
import "encoding/json"
var _ func(RequestInputSpec) (map[string]json.RawMessage, error) = RequestInput
var _ RequestInputPreview
var _ *RequestInputPreview = RequestInputSpec{}.Preview
var _ string = RequestInputSpec{}.SubmitLabel
var _ string = RequestInputViewerPage{}.FileRef
var _ RequestInputViewerBBox
var _ string = RequestInputViewerRegion{}.FieldRef
var _ []RequestInputViewerPage = RequestInputComponent{}.Pages
var _ []RequestInputViewerRegion = RequestInputComponent{}.Regions
`)
	constant, ok := pkg.Scope().Lookup("RequestInputPreviewEmailHTML").(*types.Const)
	if !ok || constant.Val().ExactString() != `"email_html"` {
		t.Fatal("expected public email_html preview constant")
	}
	assertGeneratedJSONNames(t, pkg, "RequestInputViewerPage", map[string]string{"FileRef": "file_ref"})
	assertGeneratedJSONNames(t, pkg, "RequestInputViewerRegion", map[string]string{"FieldRef": "field_ref"})
	assertGeneratedJSONNames(t, pkg, "RequestInputComponent", map[string]string{"Pages": "pages", "Regions": "regions"})
}

// assertGeneratedClient checks a real separate-file Go consumer of the emitted API.
// Comments, import aliases, parameter names and field padding are not this contract.
func assertGeneratedClient(t *testing.T, src []byte, client string) *types.Package {
	t.Helper()
	fset := token.NewFileSet()
	generated, err := parser.ParseFile(fset, "mcphub_gen.go", src, parser.AllErrors)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := parser.ParseFile(fset, "guest_contract.go", client, parser.AllErrors)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("generated", fset, []*ast.File{generated, consumer}, nil)
	if err != nil {
		t.Fatalf("generated public API: %v", err)
	}
	return pkg
}

// Only selected JSON wire names are observed; option spelling/order is not pinned.
func assertGeneratedJSONNames(t *testing.T, pkg *types.Package, typeName string, want map[string]string) {
	t.Helper()
	obj := pkg.Scope().Lookup(typeName)
	if obj == nil {
		t.Fatalf("missing generated type %s", typeName)
	}
	st, ok := obj.Type().Underlying().(*types.Struct)
	if !ok {
		t.Fatalf("generated %s is not a struct", typeName)
	}
	for field, wireName := range want {
		found := false
		for i := range st.NumFields() {
			if st.Field(i).Name() != field {
				continue
			}
			found = true
			got, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
			if got == "" {
				got = st.Field(i).Name()
			}
			if got != wireName {
				t.Errorf("%s.%s JSON name = %q, want %q", typeName, field, got, wireName)
			}
		}
		if !found {
			t.Errorf("missing generated field %s.%s", typeName, field)
		}
	}
}

func assertGeneratedCompiles(t *testing.T, src []byte) {
	t.Helper()
	typeCheckGenerated(t, src)
}

// typeCheckGenerated parses and type-checks the generated SDK as one package.
func typeCheckGenerated(t *testing.T, src []byte) *types.Package {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "mcphub_gen.go", src, parser.AllErrors)
	if err != nil {
		t.Fatalf("parse generated source: %v", err)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("generated", fset, []*ast.File{file}, nil)
	if err != nil {
		t.Fatalf("type-check generated source: %v", err)
	}
	return pkg
}

// generatedStructJSONFields returns the sorted JSON wire names of the fields of
// a struct type the generated SDK declares.
func generatedStructJSONFields(t *testing.T, src []byte, typeName string) []string {
	t.Helper()
	obj := typeCheckGenerated(t, src).Scope().Lookup(typeName)
	if obj == nil {
		t.Fatalf("generated SDK declares no type %s", typeName)
	}
	st, ok := obj.Type().Underlying().(*types.Struct)
	if !ok {
		t.Fatalf("generated %s is not a struct", typeName)
	}
	names := make([]string, 0, st.NumFields())
	for i := range st.NumFields() {
		name, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
		if name == "" {
			name = st.Field(i).Name()
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestCodegen_CreateSkillWrapper(t *testing.T) {
	out, err := Generate(manifestWith("create_skill"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(CreateSkillSpec) (CreateSkillResult, error) = CreateSkill
var _ func() (CreateSkillPreview, error) = PreviewCreateSkill
var _ string = CreateSkillSpec{}.Title
var _ string = CreateSkillSpec{}.Readme
var _ bool = CreateSkillPreview{}.PersonalOnly
`)
	assertGeneratedJSONNames(t, pkg, "CreateSkillSpec", map[string]string{"Title": "title", "Readme": "readme"})
	assertGeneratedJSONNames(t, pkg, "CreateSkillPreview", map[string]string{"PersonalOnly": "personal_only"})
	// Поля и результаты проверяются на исполняемом госте: название должно
	// попасть к хосту вместе с техническим именем и остальным черновиком.
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
	replyFor("create_skill", map[string]any{"preview":true}, "{\"personal_only\":true}")
	preview, err := PreviewCreateSkill()
	checkResult("preview", preview, err, CreateSkillPreview{PersonalOnly:true})
	spec := CreateSkillSpec{Name:"meeting-summary", Title:"Итоги встречи", Description:"Когда нужны итоги", Body:"Собери решения", Readme:"Описание навыка", RequestedTarget:"personal"}
	args := map[string]any{"name":"meeting-summary", "title":"Итоги встречи", "description":"Когда нужны итоги", "body":"Собери решения", "readme":"Описание навыка", "requested_target":"personal"}
	replyFor("create_skill", args, "{\"bundle\":\"p.u.meeting-summary\",\"version\":\"1.0.0\",\"status\":\"submitted\",\"detail\":\"Moderation required\"}")
	created, err := CreateSkill(spec)
	checkResult("create with title", created, err, CreateSkillResult{Bundle:"p.u.meeting-summary", Version:"1.0.0", Status:"submitted", Detail:"Moderation required"})
	replyFor("create_skill", args, "invalid JSON")
	hostErr = &EnvError{Code:"bad_title", Message:"Название слишком длинное"}
	created, err = CreateSkill(spec)
	checkFailure("create rejected title", created, err, CreateSkillResult{})
}`)
}

func TestCodegen_SettingsWrapper(t *testing.T) {
	out, err := Generate(manifestWith("settings"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string) (SettingsResult, error) = Settings
`)
	_ = pkg
}

func TestCodegen_ManageWrappers(t *testing.T) {
	out, err := Generate(manifestWith("list_skills", "set_skill_mode", "delete_skill", "read_skill", "update_skill", "move_skill_to_org"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func() (ListSkillsResult, error) = ListSkills
var _ func() (ListSkillsResult, error) = ListSkillsWithConnections
var _ func(string, string) error = SetSkillMode
var _ func(string) error = DeleteSkill
var _ func(string) (ReadSkillResult, error) = ReadSkill
var _ func(string, string, string, string, string) (UpdateSkillResult, error) = UpdateSkill
var _ func(string, string) (MoveSkillResult, error) = MoveSkillToOrg
var _ string = SkillSummary{}.Version
var _ bool = SkillSummary{}.CanEdit
var _ string = SkillSummary{}.Title
var _ []SkillConnection = SkillSummary{}.Connections
var _ string = SkillConnection{}.Identity
var _ []RecentSubmission = ListSkillsResult{}.RecentSubmissions
var _ string = ListSkillsResult{}.SubmissionsStatus
var _ string = ListSkillsResult{}.ConnectionsStatus
var _ string = ReadSkillResult{}.Readme
`)
	assertGeneratedJSONNames(t, pkg, "SkillSummary", map[string]string{"Version": "version", "CanEdit": "can_edit", "Title": "title", "Connections": "connections"})
	assertGeneratedJSONNames(t, pkg, "SkillConnection", map[string]string{"Identity": "identity"})
	assertGeneratedJSONNames(t, pkg, "ListSkillsResult", map[string]string{"RecentSubmissions": "recent_submissions", "SubmissionsStatus": "submissions_status", "ConnectionsStatus": "connections_status"})
	assertGeneratedJSONNames(t, pkg, "ReadSkillResult", map[string]string{"Readme": "readme"})
	// What the wrappers ask the host for is observed at the capability boundary:
	// only ListSkillsWithConnections requests connections, and UpdateSkill sends
	// each positional argument, README included, under its own wire name.
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
	replyFor("list_skills", map[string]any{}, "{\"skills\":[{\"bundle\":\"p.u.note\",\"name\":\"note\"}],\"submissions_status\":\"ok\"}")
	plain, err := ListSkills()
	checkResult("list_skills", plain, err, ListSkillsResult{Skills:[]SkillSummary{{Bundle:"p.u.note", Name:"note"}}, SubmissionsStatus:"ok"})
	replyFor("list_skills", map[string]any{"with_connections":true}, "{\"skills\":[{\"bundle\":\"p.u.note\",\"name\":\"note\",\"connections\":[{\"title\":\"Mail\",\"identity\":\"work\",\"status\":\"connected\",\"scope\":\"org\"}]}],\"submissions_status\":\"ok\",\"connections_status\":\"ok\"}")
	connected, err := ListSkillsWithConnections()
	checkResult("list_skills with connections", connected, err, ListSkillsResult{
		Skills:[]SkillSummary{{Bundle:"p.u.note", Name:"note", Connections:[]SkillConnection{{Title:"Mail", Identity:"work", Status:"connected", Scope:"org"}}}},
		SubmissionsStatus:"ok", ConnectionsStatus:"ok",
	})
	replyFor("update_skill", map[string]any{
		"bundle":"p.u.note", "base_version":"1.2.0", "description":"new description", "body":"new body", "readme":"new readme",
	}, "{\"bundle\":\"p.u.note\",\"version\":\"1.2.1\",\"status\":\"published\"}")
	updated, err := UpdateSkill("p.u.note", "1.2.0", "new description", "new body", "new readme")
	checkResult("update_skill", updated, err, UpdateSkillResult{Bundle:"p.u.note", Version:"1.2.1", Status:"published"})
}`)
}

// Сгенерированные функции выполняются на успешном ответе платформы:
// пустой *EnvError внутри интерфейса error должен считаться ошибкой теста.
func TestCodegen_ErrorWrappersReturnNilOnSuccess(t *testing.T) {
	resultless := []string{
		"set_skill_mode", "delete_skill",
		"market_uninstall", "market_update_pin",
		"market_cancel_publish", "market_delist", "hide_submission",
	}
	withResult := []string{
		"move_skill_to_org",
		"market_search", "market_detail", "market_install", "market_set_groups", "market_publish",
		"market_author_status", "list_submissions", "cancel_submission", "build_status",
		"submission_status", "mcp",
		"settings",
	}
	out, err := Generate(manifestWith(append(append([]string{}, resultless...), withResult...)...), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	runGeneratedGuest(t, out, `package main
import "encoding/json"
var calls, checked int
var lastCapability string
func capInvoke(name string, args []byte) (json.RawMessage, *EnvError) {
	calls++; lastCapability = name
	if name == "mcp" { return json.RawMessage("{\"connection_id\":\"c1\",\"result\":{}}"), nil }
	return json.RawMessage("{}"), nil
}
func check(name string, err error) {
	if calls <= checked || lastCapability != name { panic(name + ": expected actual capability invocation") }
	checked = calls
	if err != nil { panic(name + ": успешный ответ вернул ненулевой error") }
}
func main() {
	check("set_skill_mode", SetSkillMode("p.u.calc", "auto"))
	check("delete_skill", DeleteSkill("p.u.calc"))
	check("market_uninstall", MarketUninstall("p.u.calc", "personal"))
	check("market_update_pin", MarketUpdatePin("p.u.calc", "personal", nil))
	check("market_cancel_publish", MarketCancelPublish("p.u.calc"))
	check("market_delist", MarketDelist("p.u.calc"))
	check("hide_submission", HideSubmission("s1"))
	_, err := MoveSkillToOrg("p.u.calc", ""); check("move_skill_to_org", err)
	_, _, _, err = MarketSearch("calc", ""); check("market_search", err)
	_, err = MarketDetail("p.u.calc", false); check("market_detail", err)
	_, err = MarketInstall("p.u.calc", "personal", nil); check("market_install", err)
	_, err = MarketSetGroups("p.u.calc", []string{"g1"}); check("market_set_groups", err)
	_, err = MarketPublish("p.u.calc", "math", "calc"); check("market_publish", err)
	_, err = MarketAuthorStatus("p.u.calc"); check("market_author_status", err)
	_, err = ListSubmissions(); check("list_submissions", err)
	_, err = CancelSubmission("s1"); check("cancel_submission", err)
	_, err = BuildStatus("p.u.calc"); check("build_status", err)
	_, err = SubmissionStatus("p.u.calc", "1.0.0"); check("submission_status", err)
	_, err = MCPCall(MCPCallArgs{Tool:"calc", Arguments:json.RawMessage("{}")}); check("mcp", err)
	_, err = Settings("mail"); check("settings", err)
}`)
}

// Только граница WASM заменяется ответчиком из driver. Тела функций SDK,
// их типы и JSON-сериализация исполняются обычным Go без изменений.
func runGeneratedGuest(t *testing.T, src []byte, driver string) []byte {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "generated.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	decls := file.Decls[:0]
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (fn.Name.Name == "capCall" || fn.Name.Name == "capInvoke") {
			continue
		}
		decls = append(decls, decl)
	}
	file.Decls = decls
	var native bytes.Buffer
	if err := format.Node(&native, fset, file); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"go.mod":       []byte("module generatedtest\n\ngo 1.26\n"),
		"generated.go": native.Bytes(), "main.go": []byte(driver),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("выполнение сгенерированного SDK: %v\n%s", err, output)
	}
	return output
}

// TestCodegen_VersionCapsStandaloneCompile: each copy/version/files capability
// carries its own types, so a skill requiring only one of them compiles; the
// skill_versions wrappers reach every op the host serves, each with its own
// arguments.
func TestCodegen_VersionCapsStandaloneCompile(t *testing.T) {
	for _, capName := range []string{"copy_skill", "skill_versions", "read_skill_files"} {
		out, err := Generate(manifestWith(capName), "main")
		if err != nil {
			t.Fatalf("%s: generate: %v", capName, err)
		}
		assertGeneratedCompiles(t, out)
	}
	out, err := Generate(manifestWith("skill_versions"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// The driver reads each request the way the host does: a field left out and
	// a field sent with its zero value are the same request.
	runGeneratedGuest(t, out, `package main
import (
	"encoding/json"
	"fmt"
	"reflect"
)
var sent map[string]any
func capInvoke(name string, args []byte) (json.RawMessage, *EnvError) {
	if name != "skill_versions" { panic("unexpected capability " + name) }
	var req map[string]any
	if err := json.Unmarshal(args, &req); err != nil { panic(err) }
	for field, value := range req {
		switch field {
		case "op", "bundle", "install_scope", "version", "base_version", "from", "to":
			if value == nil || value == "" { delete(req, field) }
		case "enabled":
			if value == nil || value == false { delete(req, field) }
		}
	}
	sent = req
	return json.RawMessage("{}"), nil
}
func asked(wrapper string, want map[string]any) {
	if !reflect.DeepEqual(sent, want) { panic(fmt.Sprintf("%s asked the host for %v, want %v", wrapper, sent, want)) }
	sent = nil
}
func main() {
	ListSkillVersions("p.u.calc", "org")
	asked("ListSkillVersions", map[string]any{"op":"list", "bundle":"p.u.calc", "install_scope":"org"})
	RollbackSkillVersion("p.u.calc", "1.0.0", "1.2.0")
	asked("RollbackSkillVersion", map[string]any{"op":"rollback", "bundle":"p.u.calc", "version":"1.0.0", "base_version":"1.2.0"})
	UpdateSkillFromSource("p.u.calc", "1.2.0")
	asked("UpdateSkillFromSource", map[string]any{"op":"update_from_source", "bundle":"p.u.calc", "base_version":"1.2.0"})
	SetSkillCopyAutoUpdate("p.u.calc", true)
	asked("SetSkillCopyAutoUpdate", map[string]any{"op":"set_auto_update", "bundle":"p.u.calc", "enabled":true})
	RevertSkillInstall("p.u.calc", "profile", "1.1.0")
	asked("RevertSkillInstall", map[string]any{"op":"install_revert", "bundle":"p.u.calc", "install_scope":"profile", "version":"1.1.0"})
	SetSkillInstallAutoUpdate("p.u.calc", "org", true)
	asked("SetSkillInstallAutoUpdate", map[string]any{"op":"install_auto_update", "bundle":"p.u.calc", "install_scope":"org", "enabled":true})
	DiffSkillVersions("p.u.calc", "p.u.calc@1.0.0", "m.source@2.0.0")
	asked("DiffSkillVersions", map[string]any{"op":"diff", "bundle":"p.u.calc", "from":"p.u.calc@1.0.0", "to":"m.source@2.0.0"})
}`)
}

func TestCodegen_MarketDetailStandaloneCompiles(t *testing.T) {
	out, err := Generate(manifestWith("market_detail"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string, bool) (MarketDetailCard, error) = MarketDetail
`)
	_ = pkg
}

func TestCodegen_SetSkillConfigStandaloneCompiles(t *testing.T) {
	out, err := Generate(manifestWith("set_skill_config"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(SetConfigRequest) (bool, []ConfiguredScenario, error) = SetSkillConfig
`)
	_ = pkg
}

// TestCodegen_SetSkillConfigCarriesNoKeyFields: the generated SetConfigRequest
// has no field for a key value — keys are entered in the skill settings window
// (OpenSecretsUI), so a guest cannot send one through set_skill_config. The
// request carries exactly the non-secret fields the host writes, so a key field
// under any name fails here, while the reply types stay free to change.
func TestCodegen_SetSkillConfigCarriesNoKeyFields(t *testing.T) {
	out, err := Generate(manifestWith("set_skill_config"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	got := generatedStructJSONFields(t, out, "SetConfigRequest")
	if want := []string{"bundle", "group", "params", "scope"}; !slices.Equal(got, want) {
		t.Errorf("SetConfigRequest carries wire fields %v, want only the non-secret %v", got, want)
	}
}

func TestCodegen_MarketAuthorStatusStandaloneCompiles(t *testing.T) {
	out, err := Generate(manifestWith("market_author_status"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string) (MarketAuthorState, error) = MarketAuthorStatus
`)
	_ = pkg
}

// TestCodegen_MarketAndStatusCapsCompileTogether pins the other half of the
// self-containment invariant: duplicated shapes live under distinct type names,
// so the union skill-god declares compiles as one package.
func TestCodegen_MarketAndStatusCapsCompileTogether(t *testing.T) {
	out, err := Generate(manifestWith(append(append([]string{}, marketCaps...), statusCaps...)...), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string, string) ([]MarketCard, bool, string, error) = MarketSearch
var _ func(string, bool) (MarketDetailCard, error) = MarketDetail
var _ func(string, string, *ConsentGrant) ([]InstalledScenario, error) = MarketInstall
var _ func(string, string) error = MarketUninstall
var _ func(string, string, *UpdatePinConsentGrant) error = MarketUpdatePin
var _ func(string, []string) ([]string, error) = MarketSetGroups
var _ func(string, string, string) (MarketPublishRequest, error) = MarketPublish
var _ func(string) error = MarketCancelPublish
var _ func(string) error = MarketDelist
var _ func(string) (MarketAuthorState, error) = MarketAuthorStatus
var _ func() ([]SubmissionView, error) = ListSubmissions
var _ func(string) (string, error) = CancelSubmission
var _ func(string) error = HideSubmission
var _ func(string) (BuildView, error) = BuildStatus
var _ func(string, string) (SkillStatusView, error) = SubmissionStatus
`)
	_ = pkg
}

func TestCodegen_InternalSystemWrappersAvoidErrorInterface(t *testing.T) {
	out, err := Generate(manifestWith("session_file", "usage"), "main")
	if err != nil {
		t.Fatal(err)
	}
	pkg := assertGeneratedClient(t, out, `package main
var _ func(string) (SessionFile, *EnvError) = SessionFileRead
var _ func() *EnvError = UsagePreflight
var _ func(string, string, string) (UsageChargeResult, *EnvError) = UsageCharge
var _ func(string, string, string) (UsageQuoteResult, *EnvError) = UsageQuoteRUB
var _ func(string, string, string, int64) (UsageChargeResult, *EnvError) = UsageChargeRUB
`)
	_ = pkg
}

// The driver supplies wire replies at the capability boundary. Expected Go
// values are written independently of the JSON to catch lost or misnamed fields.
const authorStatusGuestDriver = `package main
import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)
var wantCapability string
var wantArgs map[string]any
var hostReply json.RawMessage
var hostErr *EnvError
var expectedError *EnvError
var invoked bool
func assertEqual(label string, got, want any) {
	if !reflect.DeepEqual(got, want) { panic(fmt.Sprintf("%s: got %#v, want %#v", label, got, want)) }
}
func replyFor(name string, args map[string]any, reply string) {
	wantCapability, wantArgs, hostReply, hostErr = name, args, json.RawMessage(reply), nil
	expectedError, invoked = nil, false
}
// Match only the known struct-decoded optionals; invalid types remain observable.
func requestValues(name string, values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for key, value := range values { out[key] = value }
	var stringsOptional, collectionsOptional []string
	switch name {
	case "author_init":
		stringsOptional = []string{"update_of", "source_snapshot"}
		collectionsOptional = []string{"source_files", "delete_files"}
	case "submit_skill_source":
		stringsOptional = []string{"update_of", "source_snapshot"}
		collectionsOptional = []string{"delete_files"}
	case "submission_status":
		stringsOptional = []string{"version"}
	}
	for _, key := range stringsOptional {
		if value, exists := out[key]; exists && (value == nil || value == "") { delete(out, key) }
	}
	for _, key := range collectionsOptional {
		if value, exists := out[key]; exists && value == nil { delete(out, key) }
	}
	if name == "list_skills" {
		if value, exists := out["with_connections"]; exists && (value == nil || value == false) { delete(out, "with_connections") }
	}
	return out
}
func capInvoke(name string, args []byte) (json.RawMessage, *EnvError) {
	assertEqual("capability", name, wantCapability)
	var gotArgs map[string]any
	if err := json.Unmarshal(args, &gotArgs); err != nil { panic(err) }
	assertEqual(name + " request", requestValues(name, gotArgs), requestValues(name, wantArgs))
	invoked = true
	if hostErr != nil { expectedError = &EnvError{Code:hostErr.Code, Message:hostErr.Message, Details:bytes.Clone(hostErr.Details)} }
	return hostReply, hostErr
}
func checkResult(label string, got any, err error, want any) {
	if !invoked { panic(label + ": expected actual capability invocation") }
	if err != nil { panic(fmt.Sprintf("%s: success returned error: %v", label, err)) }
	assertEqual(label, got, want)
}
func checkFailure(label string, got any, err error, want any) {
	if !invoked { panic(label + ": expected actual capability invocation") }
	var typed *EnvError
	if !errors.As(err, &typed) { panic(fmt.Sprintf("%s: got %T, want *EnvError", label, err)) }
	assertEqual(label + " error", typed, expectedError)
	assertEqual(label + " result", got, want)
}
`

func TestCodegen_AuthorInitBehavior(t *testing.T) {
	out, err := Generate(manifestWith("author_init"), "main")
	if err != nil {
		t.Fatal(err)
	}
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
 files:=map[string]string{"main.go":"package main"}
 replyFor("author_init",map[string]any{"update_of":"p.u.calc","source_snapshot":"snap","source_files":map[string]any{"main.go":"package main"},"delete_files":[]any{"old.go"}},"{\"current_manifest\":\"bundle: p.u.calc\",\"source_snapshot\":\"snap\",\"files\":{\"logo.png\":\"iVBOR/8=\"}}")
 got,err:=AuthorInit("p.u.calc","snap",files,[]string{"old.go"})
 checkResult("binary snapshot",got,err,AuthorInitResult{CurrentManifest:"bundle: p.u.calc",SourceSnapshot:"snap",Files:map[string][]byte{"logo.png":{0x89,'P','N','G',0xff}}})
 replyFor("author_init",map[string]any{"update_of":"","source_snapshot":"","source_files":nil,"delete_files":nil},"{\"sdk\":\"new SDK\"}")
 got,err=AuthorInit("","",nil,nil)
 checkResult("create",got,err,AuthorInitResult{SDK:"new SDK"})
 replyFor("author_init",map[string]any{"update_of":"p.u.denied","source_snapshot":"","source_files":nil,"delete_files":nil},"invalid JSON")
 hostErr=&EnvError{Code:"forbidden",Message:"source is unavailable"}
 got,err=AuthorInit("p.u.denied","",nil,nil)
 checkFailure("author_init",got,err,AuthorInitResult{})
}`)
}

func TestCodegen_SubmitSkillSourceBehavior(t *testing.T) {
	out, err := Generate(manifestWith("submit_skill_source"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
	manifestYAML := "name: calc\nversion: 2.4.0\n"
	files := map[string]string{"main.go":"package main\n", "calc.go":"const Label = \"расчёт\"\n"}
	for _, tc := range []struct {
		name, target, updateOf, reply string
		want SubmitSkillResult
	}{
		{"full status", "org", "p.u.calc", "{\"submission_id\":\"sub-23\",\"bundle\":\"p.u.calc\",\"version\":\"2.4.0\",\"status\":\"previous_version_visible\",\"reason\":\"build_failed\",\"explanation\":\"Fix this submission before retrying.\",\"detail\":\"main.go:7: undefined: Compute\",\"note\":\"Review required\",\"visible_version\":\"2.3.0\",\"required_secrets\":[\"token\",\"endpoint_key\"],\"secrets_hint\":\"Open secret slots for visible version.\"}", SubmitSkillResult{
			SubmissionID:"sub-23", Bundle:"p.u.calc", Version:"2.4.0", Status:"previous_version_visible",
			Reason:"build_failed", Explanation:"Fix this submission before retrying.", Detail:"main.go:7: undefined: Compute",
			Note:"Review required", VisibleVersion:"2.3.0", RequiredSecrets:[]string{"token", "endpoint_key"}, SecretsHint:"Open secret slots for visible version.",
		}},
		{"omitted optionals", "personal", "", "{\"bundle\":\"p.u.new\",\"version\":\"1.0.0\",\"status\":\"queued\",\"explanation\":\"Check status later.\"}", SubmitSkillResult{
			Bundle:"p.u.new", Version:"1.0.0", Status:"queued", Explanation:"Check status later.",
		}},
		{"empty values", "personal", "", "{\"submission_id\":\"\",\"bundle\":\"\",\"version\":\"\",\"status\":\"\",\"reason\":\"\",\"explanation\":\"\",\"detail\":\"\",\"note\":\"\",\"visible_version\":\"\",\"required_secrets\":[],\"secrets_hint\":\"\"}", SubmitSkillResult{RequiredSecrets:[]string{}}},
	} {
		replyFor("submit_skill_source", map[string]any{
			"manifest_yaml":manifestYAML, "source_files":map[string]any{"main.go":files["main.go"], "calc.go":files["calc.go"]},
			"requested_target":tc.target, "update_of":tc.updateOf,"source_snapshot":"snap","delete_files":[]any{"old.go"},
		}, tc.reply)
		got, err := SubmitSkillSource(manifestYAML, files, tc.target, tc.updateOf,"snap",[]string{"old.go"})
		checkResult(tc.name, got, err, tc.want)
	}
	replyFor("submit_skill_source", map[string]any{
		"manifest_yaml":manifestYAML, "source_files":map[string]any{"main.go":files["main.go"], "calc.go":files["calc.go"]},
		"requested_target":"org", "update_of":"p.u.calc","source_snapshot":"snap","delete_files":[]any{"old.go"},
	}, "invalid JSON")
	hostErr = &EnvError{Code:"invalid_source", Message:"source did not pass validation", Details:json.RawMessage("{\"file\":\"main.go\"}")}
	got, err := SubmitSkillSource(manifestYAML, files, "org", "p.u.calc","snap",[]string{"old.go"})
	checkFailure("submit_skill_source", got, err, SubmitSkillResult{})
}`)
}

func TestCodegen_SubmissionStatusBehavior(t *testing.T) {
	out, err := Generate(manifestWith("submission_status"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
	for _, tc := range []struct {
		name, bundle, version, reply string
		want SkillStatusView
	}{
		{"exact version", "p.u.calc", "2.4.0", "{\"submission_id\":\"sub-91\",\"bundle\":\"p.u.calc\",\"version\":\"2.4.0\",\"status\":\"previous_version_visible\",\"reason\":\"moderation_rejected\",\"explanation\":\"Revise the submitted version.\",\"detail\":\"Unsupported external endpoint\",\"note\":\"Use an approved endpoint\",\"visible_version\":\"2.2.0\",\"required_secrets\":[\"api_key\"],\"secrets_hint\":\"Configure api_key.\"}", SkillStatusView{
			SubmissionID:"sub-91", Bundle:"p.u.calc", Version:"2.4.0", Status:"previous_version_visible",
			Reason:"moderation_rejected", Explanation:"Revise the submitted version.", Detail:"Unsupported external endpoint",
			Note:"Use an approved endpoint", VisibleVersion:"2.2.0", RequiredSecrets:[]string{"api_key"}, SecretsHint:"Configure api_key.",
		}},
		{"latest version", "p.u.other", "", "{\"bundle\":\"p.u.other\",\"version\":\"3.0.0\",\"status\":\"building\",\"explanation\":\"Wait for this build.\"}", SkillStatusView{
			Bundle:"p.u.other", Version:"3.0.0", Status:"building", Explanation:"Wait for this build.",
		}},
		{"empty values", "p.u.empty", "1.0.0", "{\"submission_id\":\"\",\"bundle\":\"\",\"version\":\"\",\"status\":\"\",\"reason\":\"\",\"explanation\":\"\",\"detail\":\"\",\"note\":\"\",\"visible_version\":\"\",\"required_secrets\":[],\"secrets_hint\":\"\"}", SkillStatusView{RequiredSecrets:[]string{}}},
	} {
		replyFor("submission_status", map[string]any{"bundle":tc.bundle, "version":tc.version}, tc.reply)
		got, err := SubmissionStatus(tc.bundle, tc.version)
		checkResult(tc.name, got, err, tc.want)
	}
	replyFor("submission_status", map[string]any{"bundle":"p.u.missing", "version":"9.0.0"}, "invalid JSON")
	hostErr = &EnvError{Code:"not_found", Message:"submission was not found", Details:json.RawMessage("{\"version\":\"9.0.0\"}")}
	got, err := SubmissionStatus("p.u.missing", "9.0.0")
	checkFailure("submission_status", got, err, SkillStatusView{})
}`)
}

func TestCodegen_ListSubmissionsBehavior(t *testing.T) {
	out, err := Generate(manifestWith("list_submissions"), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	runGeneratedGuest(t, out, authorStatusGuestDriver+`func main() {
	for _, tc := range []struct {
		name, reply string
		want []SubmissionView
	}{
		{"multiple submissions", "{\"submissions\":[{\"id\":\"sub-42\",\"bundle\":\"p.u.calc\",\"version\":\"2.4.0\",\"state\":\"rejected\",\"status\":\"previous_version_visible\",\"explanation\":\"Revise the submission.\",\"scope\":\"org\",\"note\":\"Unsupported endpoint\",\"can_hide\":true},{\"id\":\"sub-43\",\"bundle\":\"p.u.other\",\"version\":\"1.0.0\",\"state\":\"pending\",\"status\":\"queued\",\"explanation\":\"Check status later.\",\"scope\":\"personal\",\"can_hide\":false},{\"id\":\"sub-44\",\"bundle\":\"p.u.empty\",\"version\":\"1.1.0\",\"state\":\"\",\"status\":\"\",\"explanation\":\"\",\"scope\":\"personal\",\"note\":\"\",\"can_hide\":false}]}", []SubmissionView{
			{ID:"sub-42", Bundle:"p.u.calc", Version:"2.4.0", State:"rejected", Status:"previous_version_visible", Explanation:"Revise the submission.", Scope:"org", Note:"Unsupported endpoint", CanHide:true},
			{ID:"sub-43", Bundle:"p.u.other", Version:"1.0.0", State:"pending", Status:"queued", Explanation:"Check status later.", Scope:"personal"},
			{ID:"sub-44", Bundle:"p.u.empty", Version:"1.1.0", Scope:"personal"},
		}},
		{"empty list", "{\"submissions\":[]}", []SubmissionView{}},
		{"omitted list", "{}", nil},
	} {
		replyFor("list_submissions", map[string]any{}, tc.reply)
		got, err := ListSubmissions()
		checkResult(tc.name, got, err, tc.want)
	}
	replyFor("list_submissions", map[string]any{}, "invalid JSON")
	hostErr = &EnvError{Code:"unavailable", Message:"submission store is unavailable", Details:json.RawMessage("{\"retry\":true}")}
	got, err := ListSubmissions()
	checkFailure("list_submissions", got, err, []SubmissionView(nil))
}`)
}

func TestGenerate_UnionDedupes(t *testing.T) {
	m := manifest.Manifest{Tools: []manifest.Tool{
		{ID: "a", CapabilitiesRequired: []manifest.Capability{{Name: "now"}}},
		{ID: "b", CapabilitiesRequired: []manifest.Capability{{Name: "now"}}},
	}}
	got, err := Generate(m, "main")
	if err != nil {
		t.Fatal(err)
	}
	// Actual Go rejects duplicate declarations, and this client requires Now.
	assertGeneratedClient(t, got, `package main
var _ func() (int64, error) = Now
`)
}

// TestGenerate_DeferredCapsUseGenericInvoke: a first-party capability without a
// typed wrapper still yields a compilable guest SDK, and the generic capInvoke
// helper is how the skill reaches it.
func TestGenerate_DeferredCapsUseGenericInvoke(t *testing.T) {
	for _, capName := range []string{"org_insights", "org_skills"} {
		t.Run(capName, func(t *testing.T) {
			out, err := Generate(manifestWith(capName, "request_input"), "main")
			if err != nil {
				t.Fatal(err)
			}
			assertGeneratedClient(t, out, `package main
import "encoding/json"
var _ func(string, []byte) (json.RawMessage, *EnvError) = capInvoke
var _ func(RequestInputSpec) (map[string]json.RawMessage, error) = RequestInput
`)
		})
	}
}

func TestCodegenTelegramUserStandaloneAndConfirmation(t *testing.T) {
	for _, caps := range [][]string{{"telegram_user"}, {"telegram_user", "request_input", "show_view"}} {
		out, err := Generate(manifestWith(caps...), "main")
		if err != nil {
			t.Fatal(err)
		}
		client := `package main
import "encoding/json"
var _ func(json.RawMessage) (json.RawMessage, error) = TelegramUser
`
		if len(caps) > 1 {
			client += `
var _ func(ShowViewSpec) (bool, error) = ShowView
var _ func(RequestInputSpec) (map[string]json.RawMessage, error) = RequestInput
`
		}
		assertGeneratedClient(t, out, client)
	}
}
