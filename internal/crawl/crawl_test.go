package crawl

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCrawl(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>
			<a href="/about">about</a>
			<a href="/app.js">js</a>
			<a href="https://external.example.com/x">ext</a>
			<a href="mailto:a@b.c">mail</a>
			<a href="/img/logo.png">img</a>
		</body></html>`)
	})
	mux.HandleFunc("/about", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><a href="/">home</a></body></html>`)
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, `axios.get("/api/x")`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := Crawl(srv.URL, Options{MaxPages: 10, MaxJS: 5, MaxDepth: 3, Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]bool{}
	for _, p := range res.Pages {
		pages[p.URL] = true
	}
	if !pages[srv.URL+"/"] {
		t.Error("expected seed page to be crawled")
	}
	if !pages[srv.URL+"/about"] {
		t.Error("expected /about to be crawled")
	}
	for u := range pages {
		if strings.Contains(u, "external.example.com") {
			t.Errorf("external link was followed: %s", u)
		}
	}
	if len(res.JS) != 1 || res.JS[0].URL != srv.URL+"/app.js" {
		t.Errorf("expected exactly one JS file %s/app.js, got %+v", srv.URL, res.JS)
	}
}

func TestCrawlFollowsJSImports(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><script src="/app.js"></script></head><body></body></html>`)
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, `import("/static/chunk.abc.js")`)
	})
	mux.HandleFunc("/static/chunk.abc.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, `axios.delete("/api/item")`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := Crawl(srv.URL, Options{MaxPages: 10, MaxJS: 10, MaxDepth: 3, Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	js := map[string]bool{}
	for _, f := range res.JS {
		js[f.URL] = true
	}
	if !js[srv.URL+"/app.js"] {
		t.Error("expected /app.js to be fetched")
	}
	if !js[srv.URL+"/static/chunk.abc.js"] {
		t.Error("expected imported chunk /static/chunk.abc.js to be fetched recursively")
	}
}

func TestCrawlRejectsBadSeed(t *testing.T) {
	if _, err := Crawl("://bad", Options{}); err == nil {
		t.Error("expected error for invalid seed")
	}
}
