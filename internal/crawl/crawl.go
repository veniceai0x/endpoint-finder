// Package crawl implements a same-host breadth-first web crawler that
// collects HTML pages and JavaScript bundles for analysis.
package crawl

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/veniceai0x/endpoint-finder/internal/scan"
	"github.com/veniceai0x/endpoint-finder/internal/webutil"
)

const (
	maxHTMLBody = 2 << 20
	maxJSBody   = 5 << 20
)

const quotes = "[\"'`]"
const notQuotes = "[^\"'`]"

var linkRe = regexp.MustCompile(`(?i)(?:href|src)\s*=\s*` + quotes + `(` + notQuotes + `+)` + quotes)

// Page is a crawled HTML page.
type Page struct {
	URL   string
	Depth int
	Body  []byte
}

// JSFile is a fetched JavaScript bundle.
type JSFile struct {
	URL  string
	Body []byte
}

// Options configures Crawl.
type Options struct {
	MaxPages int
	MaxJS    int
	MaxDepth int
	Timeout  time.Duration
	Client   *http.Client
}

// Result holds everything the crawler collected.
type Result struct {
	Pages     []Page
	JS        []JSFile
	Locations []string
}

type visit struct {
	u     *url.URL
	depth int
}

// Crawl starts at seed, breadth-first crawls same-host HTML pages up to
// MaxPages and MaxDepth, then fetches up to MaxJS referenced JS bundles.
func Crawl(seed string, opts Options) (*Result, error) {
	if opts.MaxPages <= 0 {
		opts.MaxPages = 50
	}
	if opts.MaxJS <= 0 {
		opts.MaxJS = 30
	}
	client := opts.Client
	if client == nil {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		client = &http.Client{Timeout: timeout}
	}
	base, err := url.Parse(seed)
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("invalid seed URL %q", seed)
	}
	if base.Path == "" {
		base.Path = "/"
	}
	host := webutil.NormalizeHost(base.Hostname())

	res := &Result{}
	seen := map[string]bool{base.String(): true}
	queue := []visit{{u: base}}
	for _, p := range []string{"/robots.txt", "/sitemap.xml"} {
		u := *base
		u.Path = p
		if !seen[u.String()] {
			seen[u.String()] = true
			queue = append(queue, visit{u: &u})
		}
	}
	jsSeen := map[string]bool{}
	locSeen := map[string]bool{}
	var jsQueue []*url.URL

	for len(queue) > 0 && len(res.Pages) < opts.MaxPages {
		v := queue[0]
		queue = queue[1:]
		body, ctype, err := fetch(client, v.u.String(), maxHTMLBody)
		if err != nil {
			continue
		}
		if isUrlIndex(v.u.Path) {
			for _, ref := range extractTextURLs(v.u, body) {
				if webutil.NormalizeHost(ref.Hostname()) != host {
					continue
				}
				ref.Fragment = ""
				if !locSeen[ref.String()] {
					locSeen[ref.String()] = true
					res.Locations = append(res.Locations, ref.String())
				}
				if !seen[ref.String()] && !webutil.IsStaticPath(ref.Path) {
					seen[ref.String()] = true
					queue = append(queue, visit{u: ref, depth: v.depth})
				}
			}
			continue
		}
		if !isHTML(ctype, body) {
			continue
		}
		res.Pages = append(res.Pages, Page{URL: v.u.String(), Depth: v.depth, Body: body})
		if v.depth >= opts.MaxDepth {
			continue
		}
		pages, js := extractLinks(v.u, body, host)
		for _, p := range pages {
			if seen[p.String()] {
				continue
			}
			seen[p.String()] = true
			queue = append(queue, visit{u: p, depth: v.depth + 1})
		}
		for _, j := range js {
			if jsSeen[j.String()] {
				continue
			}
			jsSeen[j.String()] = true
			jsQueue = append(jsQueue, j)
		}
		for _, j := range scan.ExtractJSRefs(v.u.String(), body) {
			if webutil.NormalizeHost(j.Hostname()) != host || jsSeen[j.String()] {
				continue
			}
			jsSeen[j.String()] = true
			jsQueue = append(jsQueue, j)
		}
	}

	for i := 0; i < len(jsQueue); i++ {
		j := jsQueue[i]
		if len(res.JS) >= opts.MaxJS {
			break
		}
		body, _, err := fetch(client, j.String(), maxJSBody)
		if err != nil {
			continue
		}
		res.JS = append(res.JS, JSFile{URL: j.String(), Body: body})
		for _, ref := range scan.ExtractJSRefs(j.String(), body) {
			if webutil.NormalizeHost(ref.Hostname()) != host || jsSeen[ref.String()] {
				continue
			}
			jsSeen[ref.String()] = true
			jsQueue = append(jsQueue, ref)
		}
	}
	return res, nil
}

func fetch(client *http.Client, rawURL string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "endpoint-finder/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, "", err
	}
	return body, resp.Header.Get("Content-Type"), nil
}

var textURLRe = regexp.MustCompile(`https?://[^\s<>"']+`)

// extractTextURLs pulls absolute and root-relative URLs out of a text
// resource such as robots.txt or a sitemap.
func extractTextURLs(base *url.URL, body []byte) []*url.URL {
	var out []*url.URL
	add := func(ref string) {
		u, err := url.Parse(strings.TrimSpace(ref))
		if err != nil {
			return
		}
		out = append(out, base.ResolveReference(u))
	}
	for _, m := range textURLRe.FindAllString(string(body), -1) {
		add(strings.TrimRight(m, ".,;)]}'\""))
	}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, ":"); i >= 0 {
			line = strings.TrimSpace(line[i+1:])
		}
		if strings.HasPrefix(line, "/") && !strings.HasPrefix(line, "//") {
			add(line)
		}
	}
	return out
}

func isUrlIndex(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, "robots.txt") || strings.Contains(l, "sitemap") && strings.HasSuffix(l, ".xml")
}

func isHTML(ctype string, body []byte) bool {
	c := strings.ToLower(ctype)
	if strings.Contains(c, "text/html") || strings.Contains(c, "application/xhtml") {
		return true
	}
	if c != "" {
		return false
	}
	head := string(body)
	if len(head) > 512 {
		head = head[:512]
	}
	head = strings.ToLower(head)
	return strings.Contains(head, "<html") || strings.Contains(head, "<!doctype")
}

func extractLinks(base *url.URL, body []byte, host string) (pages, js []*url.URL) {
	for _, m := range linkRe.FindAllStringSubmatch(string(body), -1) {
		ref := strings.TrimSpace(m[1])
		if ref == "" || strings.HasPrefix(ref, "#") {
			continue
		}
		lower := strings.ToLower(ref)
		if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "javascript:") ||
			strings.HasPrefix(lower, "tel:") || strings.HasPrefix(lower, "data:") {
			continue
		}
		u, err := url.Parse(ref)
		if err != nil {
			continue
		}
		ru := base.ResolveReference(u)
		if ru.Scheme != "http" && ru.Scheme != "https" {
			continue
		}
		if webutil.NormalizeHost(ru.Hostname()) != host {
			continue
		}
		ru.Fragment = ""
		switch {
		case webutil.IsJSPath(ru.Path):
			js = append(js, ru)
		case !webutil.IsStaticPath(ru.Path):
			pages = append(pages, ru)
		}
	}
	return pages, js
}
