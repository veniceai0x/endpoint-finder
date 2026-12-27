package scan

import (
	"strings"
	"testing"
)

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
		got[e.Method+" "+e.Path] = e.Parameters
	}
	want := map[string][]string{
		"GET /api/users":          {"id"},
		"POST /api/login":         {"avatar"},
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
		got[e.Method+" "+e.Path] = e.Parameters
	}
	for _, want := range []string{"DELETE /api/item/1", "TRACE /api/debug", "PATCH /api/profile", "TRACE /api/trace"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing endpoint %s; got %v", want, keys(got))
		}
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
		got[e.Method+" "+e.URL] = e.Parameters
	}
	post, ok := got["POST https://example.com/api/signup"]
	if !ok {
		t.Fatalf("missing signup endpoint; got %v", keys(got))
	}
	if strings.Join(post, ",") != "token,username" {
		t.Errorf("signup params = %v, want [token username]", post)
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
