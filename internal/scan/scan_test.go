package scan

import (
	"strings"
	"testing"

	"github.com/veniceai0x/endpoint-finder/internal/model"
)

func paramNames(ps []model.Parameter) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

func TestAnalyzeJSExtractsEndpoints(t *testing.T) {
	js := `
		axios.get("/api/users?id=1");
		axios.post("/api/login", {user: "a", pass: "b"});
		fetch("/api/data", {method: "POST"});
		fetch("/api/other");
		const u = "https://api.example.com/v1/items?limit=10";
		const r = "/dashboard/settings";
		const staticFile = "/assets/app.css";
		const img = "/logo.png";
		formData.append("avatar", file);
	`
	base := "https://example.com/static/app.js"
	eps := AnalyzeJS(base, base, []byte(js))
	got := map[string][]string{}
	for _, e := range eps {
		got[e.Method+" "+e.Path] = paramNames(e.Parameters)
	}
	want := map[string][]string{
		"GET /api/users":          {"id"},
		"POST /api/login":         {"avatar", "pass", "user"},
		"POST /api/data":          {"avatar"},
		"GET /api/other":          {},
		"GET /v1/items":           {"limit"},
		"GET /dashboard/settings": {},
	}
	for k, params := range want {
		p, ok := got[k]
		if !ok {
			t.Errorf("missing endpoint %s; got %v", k, keys(got))
			continue
		}
		if strings.Join(p, ",") != strings.Join(params, ",") {
			t.Errorf("%s params = %v, want %v", k, p, params)
		}
	}
	if _, ok := got["GET /assets/app.css"]; ok {
		t.Error("static css route should be filtered")
	}
	if _, ok := got["GET /logo.png"]; ok {
		t.Error("static image route should be filtered")
	}
}

func TestAnalyzeJSQueryParamValues(t *testing.T) {
	eps := AnalyzeJS("https://example.com/app.js", "https://example.com/app.js", []byte(`axios.get("/api/users?id=1&role=admin");`))
	for _, e := range eps {
		if e.Path != "/api/users" {
			continue
		}
		for _, p := range e.Parameters {
			if p.In != "query" {
				t.Errorf("param %s has in=%s, want query", p.Name, p.In)
			}
		}
		if len(e.Parameters) != 2 || e.Parameters[0].Value != "1" || e.Parameters[1].Value != "admin" {
			t.Errorf("query values not captured: %+v", e.Parameters)
		}
		return
	}
	t.Error("endpoint /api/users not found")
}

func TestAnalyzeJSPathParams(t *testing.T) {
	eps := AnalyzeJS("https://example.com/app.js", "https://example.com/app.js", []byte(`axios.get("/api/users/{id}/posts/:postId");`))
	for _, e := range eps {
		if e.Path != "/api/users/{id}/posts/:postId" {
			continue
		}
		names := paramNames(e.Parameters)
		if strings.Join(names, ",") != "id,postId" {
			t.Errorf("path params = %v, want [id postId]", names)
		}
		for _, p := range e.Parameters {
			if p.In != "path" {
				t.Errorf("param %s has in=%s, want path", p.Name, p.In)
			}
		}
		return
	}
	t.Error("endpoint with path params not found")
}

func TestAnalyzeJSBodyParams(t *testing.T) {
	js := `fetch("/api/save", {method: "POST", body: JSON.stringify({title: "x", tags: ["a", "b"]})});`
	eps := AnalyzeJS("https://example.com/app.js", "https://example.com/app.js", []byte(js))
	for _, e := range eps {
		if e.Method != "POST" || e.Path != "/api/save" {
			continue
		}
		if names := paramNames(e.Parameters); strings.Join(names, ",") != "tags,title" {
			t.Errorf("body params = %v, want [tags title]", names)
		}
		for _, p := range e.Parameters {
			if p.In != "body" {
				t.Errorf("param %s has in=%s, want body", p.Name, p.In)
			}
		}
		return
	}
	t.Error("POST /api/save not found")
}

func TestAnalyzeJSBodyParamsPerEndpoint(t *testing.T) {
	js := `axios.post("/api/a", {x: 1}); axios.post("/api/b", {y: 2});`
	eps := AnalyzeJS("https://example.com/app.js", "https://example.com/app.js", []byte(js))
	got := map[string][]string{}
	for _, e := range eps {
		got[e.Method+" "+e.Path] = paramNames(e.Parameters)
	}
	if names := got["POST /api/a"]; strings.Join(names, ",") != "x" {
		t.Errorf("/api/a params = %v, want [x]", names)
	}
	if names := got["POST /api/b"]; strings.Join(names, ",") != "y" {
		t.Errorf("/api/b params = %v, want [y]", names)
	}
}

func TestAnalyzeJSAllMethods(t *testing.T) {
	js := `
		xhr.open("DELETE", "/api/item/1");
		xhr.open("TRACE", "/api/debug");
		api.patch("/api/profile");
		fetch("/api/trace", {method: "TRACE"});
	`
	base := "https://example.com/app.js"
	eps := AnalyzeJS(base, base, []byte(js))
	got := map[string][]string{}
	for _, e := range eps {
		got[e.Method+" "+e.Path] = paramNames(e.Parameters)
	}
	for _, want := range []string{"DELETE /api/item/1", "TRACE /api/debug", "PATCH /api/profile", "TRACE /api/trace"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing endpoint %s; got %v", want, keys(got))
		}
	}
}

func TestAnalyzeJSSkipsClaimedRefs(t *testing.T) {
	js := `axios.post("https://api.example.com/x", {});`
	eps := AnalyzeJS("https://example.com/app.js", "https://example.com/app.js", []byte(js))
	getCount := 0
	for _, e := range eps {
		if e.Method == "GET" && e.Path == "/x" {
			getCount++
		}
	}
	if getCount != 0 {
		t.Errorf("expected no synthetic GET for axios-claimed URL, got %d", getCount)
	}
}

func TestExtractJSRefs(t *testing.T) {
	body := []byte(`
		import("/static/js/chunk.123.js");
		const l = require('./lazy.js');
		const s = "https://cdn.example.com/lib.js";
		const notJs = "/api/data";
	`)
	refs := ExtractJSRefs("https://example.com/static/app.js", body)
	got := map[string]bool{}
	for _, r := range refs {
		got[r.String()] = true
	}
	for _, want := range []string{
		"https://example.com/static/js/chunk.123.js",
		"https://example.com/static/lazy.js",
		"https://cdn.example.com/lib.js",
	} {
		if !got[want] {
			t.Errorf("missing ref %s; got %v", want, got)
		}
	}
	if got["https://example.com/api/data"] {
		t.Error("non-JS reference should not be returned")
	}
}

func TestAnalyzeHTMLForms(t *testing.T) {
	html := `
		<form action="/api/signup" method="post">
			<input type="text" name="username">
			<input type="hidden" name="token" value="abc">
		</form>
		<form><input name="q"></form>
	`
	page := "https://example.com/register"
	eps := AnalyzeHTML(page, page, []byte(html))
	got := map[string][]string{}
	for _, e := range eps {
		got[e.Method+" "+e.URL] = paramNames(e.Parameters)
	}
	post, ok := got["POST https://example.com/api/signup"]
	if !ok {
		t.Fatalf("missing signup endpoint; got %v", keys(got))
	}
	if strings.Join(post, ",") != "token,username" {
		t.Errorf("signup params = %v, want [token username]", post)
	}
	for _, e := range eps {
		if e.Method != "POST" {
			continue
		}
		for _, p := range e.Parameters {
			if p.Name == "token" {
				if !p.Hidden || p.Value != "abc" || p.In != "form" {
					t.Errorf("hidden input details wrong: %+v", p)
				}
			}
		}
	}
	get, ok := got["GET https://example.com/register"]
	if !ok {
		t.Fatalf("missing fallback form endpoint; got %v", keys(got))
	}
	if strings.Join(get, ",") != "q" {
		t.Errorf("fallback form params = %v, want [q]", get)
	}
}

func keys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
