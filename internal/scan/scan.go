// Package scan extracts endpoints, routes, and parameters from JavaScript
// bundles and HTML pages using pattern matching.
package scan

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/veniceai0x/endpoint-finder/internal/model"
	"github.com/veniceai0x/endpoint-finder/internal/webutil"
)

const quotes = "[\"'`]"
const notQuotes = "[^\"'`]"

var (
	absURLRe = regexp.MustCompile(`https?://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)
	routeRe  = regexp.MustCompile(quotes + `(/[A-Za-z0-9_./~%{}:-?=&]+)` + quotes)
	axiosRe  = regexp.MustCompile(`(?i)\baxios\.(get|post|put|delete|patch|head|options)\s*\(\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	fetchRe  = regexp.MustCompile(`(?is)fetch\s*\(\s*` + quotes + `(` + notQuotes + `+)` + quotes + `([^)]*)\)`)
	methodRe = regexp.MustCompile(`(?i)method\s*:\s*` + quotes + `(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|TRACE|CONNECT)` + quotes)
	xhrRe    = regexp.MustCompile(`(?i)\.open\(\s*` + quotes + `(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|TRACE|CONNECT)` + quotes + `\s*,\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	verbRe   = regexp.MustCompile(`\.(get|post|put|delete|patch|head|options|trace)\(\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	jsRefRe  = regexp.MustCompile(quotes + `(` + notQuotes + `*\.js` + notQuotes + `*)` + quotes)
	appendRe = regexp.MustCompile(`(?i)\.(?:append|set)\(\s*` + quotes + `([A-Za-z_][A-Za-z0-9_.~-]*)` + quotes)

	formRe  = regexp.MustCompile(`(?is)<form\s*([^>]*)>(.*?)</form>`)
	attrsRe = regexp.MustCompile(`(?i)([a-zA-Z][a-zA-Z0-9-]*)\s*=\s*` + quotes + `(` + notQuotes + `*)` + quotes)
	inputRe = regexp.MustCompile(`(?is)<(input|select|textarea)\b([^>]*)>`)
)

// AnalyzeJS extracts endpoints from a JavaScript bundle. base is the URL the
// bundle was served from and is used to resolve relative paths; source is
// recorded as the origin of each finding.
func AnalyzeJS(base, source string, body []byte) []model.Endpoint {
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	content := string(body)
	var eps []model.Endpoint
	claimed := map[string]bool{}
	add := func(method, ref string) {
		if e := makeEndpoint(b, method, ref, source); e != nil {
			eps = append(eps, *e)
		}
	}

	for _, m := range axiosRe.FindAllStringSubmatch(content, -1) {
		claimed[m[2]] = true
		add(strings.ToUpper(m[1]), m[2])
	}
	for _, m := range fetchRe.FindAllStringSubmatch(content, -1) {
		claimed[m[1]] = true
		method := "GET"
		if mm := methodRe.FindStringSubmatch(m[2]); mm != nil {
			method = strings.ToUpper(mm[1])
		}
		add(method, m[1])
	}
	for _, m := range xhrRe.FindAllStringSubmatch(content, -1) {
		claimed[m[2]] = true
		add(strings.ToUpper(m[1]), m[2])
	}
	for _, m := range verbRe.FindAllStringSubmatch(content, -1) {
		ref := m[2]
		if claimed[ref] || (!strings.HasPrefix(ref, "/") && !strings.Contains(ref, "://")) {
			continue
		}
		claimed[ref] = true
		add(strings.ToUpper(m[1]), ref)
	}
	for _, m := range absURLRe.FindAllString(content, -1) {
		ref := strings.TrimRight(m, ".,;)]}'\"")
		if !claimed[ref] {
			add("GET", ref)
		}
	}
	for _, m := range routeRe.FindAllStringSubmatch(content, -1) {
		if !claimed[m[1]] {
			add("GET", m[1])
		}
	}

	fields := map[string]bool{}
	for _, m := range appendRe.FindAllStringSubmatch(content, -1) {
		fields[m[1]] = true
	}
	if len(fields) > 0 {
		fieldList := make([]string, 0, len(fields))
		for f := range fields {
			fieldList = append(fieldList, f)
		}
		for i := range eps {
			switch eps[i].Method {
			case "GET", "HEAD", "OPTIONS":
			default:
				eps[i].Parameters = unionStrings(eps[i].Parameters, fieldList)
			}
		}
	}
	return eps
}

// ExtractJSRefs returns the URLs of JavaScript files referenced from a
// script or page body, such as static imports, dynamic imports, require
// calls, and chunk URLs. Relative references are resolved against base.
func ExtractJSRefs(base string, body []byte) []*url.URL {
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	var out []*url.URL
	for _, m := range jsRefRe.FindAllStringSubmatch(string(body), -1) {
		u, err := url.Parse(strings.TrimSpace(m[1]))
		if err != nil {
			continue
		}
		ru := b.ResolveReference(u)
		if (ru.Scheme != "http" && ru.Scheme != "https") || ru.Host == "" {
			continue
		}
		ru.Fragment = ""
		out = append(out, ru)
	}
	return out
}

// AnalyzeHTML extracts endpoints from HTML forms, including hidden inputs,
// using each form's action and method.
func AnalyzeHTML(pageURL, source string, body []byte) []model.Endpoint {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var eps []model.Endpoint
	for _, fm := range formRe.FindAllStringSubmatch(string(body), -1) {
		attrs := parseAttrs(fm[1])
		method := "GET"
		if m := attrs["method"]; m != "" {
			method = strings.ToUpper(m)
		}
		action := attrs["action"]
		if action == "" {
			action = pageURL
		}
		e := makeEndpoint(base, method, action, source)
		if e == nil {
			continue
		}
		var names []string
		for _, im := range inputRe.FindAllStringSubmatch(fm[2], -1) {
			if n := parseAttrs(im[2])["name"]; n != "" {
				names = append(names, n)
			}
		}
		e.Parameters = unionStrings(e.Parameters, names)
		eps = append(eps, *e)
	}
	return eps
}

// makeEndpoint resolves ref against base and builds an Endpoint. It returns
// nil for refs that are not usable HTTP endpoints or static assets.
func makeEndpoint(base *url.URL, method, ref, source string) *model.Endpoint {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	u, err := url.Parse(ref)
	if err != nil {
		return nil
	}
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return nil
	}
	ru := base.ResolveReference(u)
	if ru.Host == "" {
		return nil
	}
	params := queryKeys(u)
	ru.Fragment = ""
	ru.RawQuery = ""
	p := ru.Path
	if p == "" {
		p = "/"
	}
	if badRoute(p) {
		return nil
	}
	return &model.Endpoint{
		Method:     method,
		URL:        ru.String(),
		Path:       p,
		Parameters: params,
		Sources:    []string{source},
	}
}

func badRoute(p string) bool {
	if len(p) < 2 || len(p) > 200 {
		return true
	}
	if strings.Contains(p, "node_modules") {
		return true
	}
	return webutil.IsStaticPath(p)
}

func queryKeys(u *url.URL) []string {
	if u == nil || u.RawQuery == "" {
		return nil
	}
	set := map[string]bool{}
	for k := range u.Query() {
		set[k] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func parseAttrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range attrsRe.FindAllStringSubmatch(s, -1) {
		out[strings.ToLower(m[1])] = m[2]
	}
	return out
}

func unionStrings(a, b []string) []string {
	out := append(append([]string(nil), a...), b...)
	sort.Strings(out)
	dedup := out[:0]
	for i, s := range out {
		if i == 0 || s != out[i-1] {
			dedup = append(dedup, s)
		}
	}
	return dedup
}
