package codegen

import (
	"bytes"
	"fmt"
	"go/format"
	"sort"

	"github.com/iskradevs/skillsdk/manifest"
)

// capsNeedingBase64 names the capabilities whose section decodes or encodes
// base64 wire values: store, secret, artifact, run_files and session_file carry
// arbitrary blob bytes; http's HTTPResponse.BodyBytes() and http_probe's
// HTTPProbeResult.BodyBytes() decode BodyB64 (binary responses, e.g. PDF
// downloads); webdav's WebdavPutBytes/WebdavGetBytes carry file bytes the same
// way. The boilerplate import block pulls in encoding/base64 only when one of
// these sections is emitted, so every other golden stays byte-unchanged.
var capsNeedingBase64 = map[string]bool{
	"store": true, "secret": true, "artifact": true, "run_files": true,
	"http": true, "http_probe": true, "session_file": true, "webdav": true,
}

// knownCaps maps each base capability the SDK supports to its template file.
// session_file and usage are reserved for first-party manifests; platform
// ingest/runtime enforce their trusted system-bundle allowlist.
var knownCaps = map[string]string{
	"telegram_user":         "templates/telegram_user.tmpl",
	"http":                  "templates/http.tmpl",
	"kv":                    "templates/kv.tmpl",
	"log":                   "templates/log.tmpl",
	"now":                   "templates/now.tmpl",
	"random":                "templates/random.tmpl",
	"sleep":                 "templates/sleep.tmpl",
	"llm":                   "templates/llm.tmpl",
	"secret":                "templates/secret.tmpl",
	"oauth":                 "templates/oauth.tmpl",
	"progress":              "templates/progress.tmpl",
	"show_view":             "templates/showview.tmpl",
	"request_input":         "templates/requestinput.tmpl",
	"create_skill":          "templates/create_skill.tmpl",
	"store":                 "templates/store.tmpl",
	"artifact":              "templates/artifact.tmpl",
	"settings":              "templates/settings.tmpl",
	"open_secrets_ui":       "templates/open_secrets_ui.tmpl",
	"describe_skill_config": "templates/describe_skill_config.tmpl",
	"set_skill_config":      "templates/set_skill_config.tmpl",
	"run_files":             "templates/run_files.tmpl",
	"session_file":          "templates/session_file.tmpl",
	"usage":                 "templates/usage.tmpl",
	"list_skills":           "templates/list_skills.tmpl",
	"set_skill_mode":        "templates/set_skill_mode.tmpl",
	"delete_skill":          "templates/delete_skill.tmpl",
	"read_skill":            "templates/read_skill.tmpl",
	"update_skill":          "templates/update_skill.tmpl",
	"move_skill_to_org":     "templates/move_skill_to_org.tmpl",
	"email":                 "templates/email.tmpl",
	"exchange":              "templates/exchange.tmpl",
	"caldav":                "templates/caldav.tmpl",
	"carddav":               "templates/carddav.tmpl",
	"webdav":                "templates/webdav.tmpl",
	"external_sql":          "templates/external_sql.tmpl",
	"webhook_inbox":         "templates/webhook_inbox.tmpl",
	"html_sanitize":         "templates/html_sanitize.tmpl",
	"mcp":                   "templates/mcp.tmpl",
	"mcp_probe":             "templates/mcp_probe.tmpl",
	"http_probe":            "templates/http_probe.tmpl",

	"author_init":         "templates/author_init.tmpl",
	"submit_skill_source": "templates/submit_skill_source.tmpl",

	// Storefront and submission-status capabilities of the chat skill-management
	// surface (skill-god only; the platform capability backend enforces the
	// bundle guard). Each section declares its own types: shapes shared by two
	// capabilities are duplicated under distinct names so any subset compiles.
	"market_search":         "templates/market_search.tmpl",
	"market_detail":         "templates/market_detail.tmpl",
	"market_install":        "templates/market_install.tmpl",
	"market_uninstall":      "templates/market_uninstall.tmpl",
	"market_update_pin":     "templates/market_update_pin.tmpl",
	"market_set_groups":     "templates/market_set_groups.tmpl",
	"market_publish":        "templates/market_publish.tmpl",
	"market_cancel_publish": "templates/market_cancel_publish.tmpl",
	"market_delist":         "templates/market_delist.tmpl",
	"market_author_status":  "templates/market_author_status.tmpl",
	"list_submissions":      "templates/list_submissions.tmpl",
	"cancel_submission":     "templates/cancel_submission.tmpl",
	"hide_submission":       "templates/hide_submission.tmpl",
	"build_status":          "templates/build_status.tmpl",
	"submission_status":     "templates/submission_status.tmpl",

	// Copies, versions and files of skills from chat (skill-god only; the
	// platform capability backend enforces the bundle guard). Each section
	// declares its own types so any subset compiles.
	"copy_skill":       "templates/copy_skill.tmpl",
	"skill_versions":   "templates/skill_versions.tmpl",
	"read_skill_files": "templates/read_skill_files.tmpl",
}

func isDeferredCap(name string) bool {
	// org_insights and org_skills ship a thin guest wrapper written by the
	// first-party skill itself: the shared capInvoke ABI helper is generated,
	// while the typed response shape stays with the capability backend on purpose.
	return name == "org_insights" || name == "org_skills"
}

// Generate produces the guest SDK source for a bundle manifest: frozen ABI
// boilerplate plus typed wrappers for the UNION of capabilities_required across
// all tools. pkg is the guest package name (usually "main"). Output is
// gofmt-formatted; a format failure is returned as an error (never emit
// unformatted source).
func Generate(m manifest.Manifest, pkg string) ([]byte, error) {
	known, deferred, err := collectCaps(m)
	if err != nil {
		return nil, err
	}

	needsBase64 := false
	for _, name := range known {
		if capsNeedingBase64[name] {
			needsBase64 = true
		}
	}

	var buf bytes.Buffer
	if err := boilerplateTmpl.Execute(&buf, boilerplateData{Package: pkg, Deferred: deferred, NeedsBase64: needsBase64}); err != nil {
		return nil, fmt.Errorf("execute boilerplate: %w", err)
	}
	// Capability sections are static Go fragments (no template syntax): only the
	// boilerplate is executed as a template. Each is appended verbatim, then the
	// whole buffer is gofmt-normalized below.
	for _, name := range known {
		body, err := templatesFS.ReadFile(knownCaps[name])
		if err != nil {
			return nil, fmt.Errorf("read section %q: %w", name, err)
		}
		buf.WriteString("\n")
		buf.Write(body)
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return src, nil
}

// collectCaps returns the sorted union of known base capabilities required by
// the bundle, plus the sorted list of skipped reserved capabilities. An unknown,
// non-reserved capability is a hard error (no silent default — CLAUDE.md).
func collectCaps(m manifest.Manifest) (known, deferred []string, err error) {
	knownSet := map[string]bool{}
	defSet := map[string]bool{}
	for _, tool := range m.Tools {
		for _, capReq := range tool.CapabilitiesRequired {
			name := capReq.Name
			switch {
			case knownCaps[name] != "":
				knownSet[name] = true
			case isDeferredCap(name):
				defSet[name] = true
			default:
				return nil, nil, fmt.Errorf("unknown capability %q (tool %q): no generator section and not a reserved capability", name, tool.ID)
			}
		}
	}
	return sortedKeys(knownSet), sortedKeys(defSet), nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
