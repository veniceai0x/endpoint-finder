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
	routeRe  = regexp.MustCompile(quotes + `(/[A-Za-z0-9_./~%{}:$?=&*-]+)` + quotes)
	axiosRe  = regexp.MustCompile(`(?i)\baxios\.(get|post|put|delete|patch|head|options)\s*\(\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	fetchRe  = regexp.MustCompile(`(?is)fetch\s*\(\s*` + quotes + `(` + notQuotes + `+)` + quotes + `([^)]*)\)`)
	xhrRe    = regexp.MustCompile(`(?i)\.open\(\s*` + quotes + `(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|TRACE|CONNECT)` + quotes + `\s*,\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	verbRe   = regexp.MustCompile(`\.(get|post|put|delete|patch|head|options|trace)\(\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	jsRefRe  = regexp.MustCompile(quotes + `(` + notQuotes + `*\.js` + notQuotes + `*)` + quotes)

	urlPropRe    = regexp.MustCompile(`(?i)\b(?:url|uri|endpoint|route|path|api)\s*:\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	setHeaderRe  = regexp.MustCompile(`(?i)\.setRequestHeader\(\s*` + quotes + `([A-Za-z_][A-Za-z0-9_.-]*)` + quotes)
	headersObjRe = regexp.MustCompile(`(?i)\bheaders\s*:\s*`)

	methodRe = regexp.MustCompile(`(?i)method\s*:\s*` + quotes + `(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|TRACE|CONNECT)` + quotes)
	appendRe = regexp.MustCompile(`(?i)\.(?:append|set)\(\s*` + quotes + `([A-Za-z_][A-Za-z0-9_.~-]*)` + quotes)

	stringifyRe = regexp.MustCompile(`JSON\.stringify\(\s*`)
	bodyObjRe   = regexp.MustCompile(`\bbody\s*:\s*`)

	attrURLRe   = regexp.MustCompile(`(?i)\b(?:action|formaction|data-[a-z0-9-]*(?:url|uri|endpoint|route|api|href)[a-z0-9-]*)\s*=\s*` + quotes + `(` + notQuotes + `+)` + quotes)
	pathTplRe   = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_.]*)\}`)
	pathColonRe = regexp.MustCompile(`(?:^|/):([A-Za-z_][A-Za-z0-9_]*)`)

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
	add := func(method, ref string, extra []model.Parameter) {
		if e := makeEndpoint(b, method, ref, source); e != nil {
			e.Parameters = model.MergeParameters(e.Parameters, extra)
			eps = append(eps, *e)
		}
	}

	for _, mi := range axiosRe.FindAllStringSubmatchIndex(content, -1) {
		method := strings.ToUpper(content[mi[2]:mi[3]])
		ref := content[mi[4]:mi[5]]
		claimed[ref] = true
		var bodyParams []model.Parameter
		switch method {
		case "POST", "PUT", "PATCH":
			bodyParams = objectParamsAfter(content, mi[1])
		}
		add(method, ref, bodyParams)
	}
	for _, mi := range fetchRe.FindAllStringSubmatchIndex(content, -1) {
		ref := content[mi[2]:mi[3]]
		claimed[ref] = true
		method := "GET"
		opts := content[mi[4]:mi[5]]
		if mm := methodRe.FindStringSubmatch(opts); mm != nil {
			method = strings.ToUpper(mm[1])
		}
		var bodyParams []model.Parameter
		for _, re := range []*regexp.Regexp{stringifyRe, bodyObjRe} {
			for _, loc := range re.FindAllStringIndex(opts, -1) {
				rest := strings.TrimLeft(content[mi[4]+loc[1]:], " \t\r\n")
				if strings.HasPrefix(rest, "{") {
					bodyParams = append(bodyParams, paramsFromKeys(objectKeys(rest))...)
				}
			}
		}
		add(method, ref, bodyParams)
	}
	for _, mi := range xhrRe.FindAllStringSubmatchIndex(content, -1) {
		ref := content[mi[4]:mi[5]]
		claimed[ref] = true
		add(strings.ToUpper(content[mi[2]:mi[3]]), ref, nil)
	}
	for _, mi := range verbRe.FindAllStringSubmatchIndex(content, -1) {
		ref := content[mi[4]:mi[5]]
		if claimed[ref] || (!strings.HasPrefix(ref, "/") && !strings.Contains(ref, "://")) {
			continue
		}
		claimed[ref] = true
		add(strings.ToUpper(content[mi[2]:mi[3]]), ref, objectParamsAfter(content, mi[1]))
	}
	for _, mi := range urlPropRe.FindAllStringSubmatchIndex(content, -1) {
		ref := content[mi[2]:mi[3]]
		if claimed[ref] {
			continue
		}
		claimed[ref] = true
		method := "GET"
		after := content[mi[1]:]
		if len(after) > 300 {
			after = after[:300]
		}
		if mm := methodRe.FindStringSubmatch(after); mm != nil {
			method = strings.ToUpper(mm[1])
		}
		add(method, ref, nil)
	}
	for _, m := range absURLRe.FindAllString(content, -1) {
		ref := strings.TrimRight(m, ".,;)]}'\"")
		if !claimed[ref] {
			add("GET", ref, nil)
		}
	}
	for _, m := range routeRe.FindAllStringSubmatch(content, -1) {
		if !claimed[m[1]] {
			add("GET", m[1], nil)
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
		sort.Strings(fieldList)
		formParams := paramsFromKeys(fieldList)
		for i := range eps {
			switch eps[i].Method {
			case "GET", "HEAD", "OPTIONS":
			default:
				eps[i].Parameters = model.MergeParameters(eps[i].Parameters, formParams)
			}
		}
	}

	headerSet := map[string]bool{}
	for _, m := range setHeaderRe.FindAllStringSubmatch(content, -1) {
		headerSet[m[1]] = true
	}
	for _, loc := range headersObjRe.FindAllStringIndex(content, -1) {
		rest := strings.TrimLeft(content[loc[1]:], " \t\r\n")
		if strings.HasPrefix(rest, "{") {
			for _, k := range objectKeys(rest) {
				headerSet[k] = true
			}
		}
	}
	if len(headerSet) > 0 {
		list := make([]string, 0, len(headerSet))
		for h := range headerSet {
			list = append(list, h)
		}
		sort.Strings(list)
		headerParams := make([]model.Parameter, 0, len(list))
		for _, h := range list {
			headerParams = append(headerParams, model.Parameter{Name: h, In: "header"})
		}
		for i := range eps {
			eps[i].Parameters = model.MergeParameters(eps[i].Parameters, headerParams)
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
	claimed := map[string]bool{}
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
		claimed[action] = true
		e := makeEndpoint(base, method, action, source)
		if e == nil {
			continue
		}
		var params []model.Parameter
		for _, im := range inputRe.FindAllStringSubmatch(fm[2], -1) {
			ia := parseAttrs(im[2])
			if n := ia["name"]; n != "" {
				params = append(params, model.Parameter{
					Name:   n,
					Value:  ia["value"],
					In:     "form",
					Hidden: strings.EqualFold(ia["type"], "hidden"),
				})
			}
		}
		e.Parameters = model.MergeParameters(e.Parameters, params)
		eps = append(eps, *e)
	}
	for _, m := range attrURLRe.FindAllStringSubmatch(string(body), -1) {
		ref := m[1]
		if claimed[ref] {
			continue
		}
		if e := makeEndpoint(base, "GET", ref, source); e != nil {
			eps = append(eps, *e)
		}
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
	ru := u
	if base != nil {
		ru = base.ResolveReference(u)
	}
	if ru.Host == "" {
		return nil
	}
	params := queryParams(u)
	ru.Fragment = ""
	ru.RawQuery = ""
	p := ru.Path
	if p == "" {
		p = "/"
	}
	if badRoute(p) {
		return nil
	}
	params = append(params, pathParams(p)...)
	raw := ru.String()
	raw = strings.ReplaceAll(raw, "%7B", "{")
	raw = strings.ReplaceAll(raw, "%7D", "}")
	return &model.Endpoint{
		Method:     method,
		URL:        raw,
		Path:       p,
		Parameters: params,
		Sources:    []string{source},
	}
}

// EndpointFromURL builds a GET endpoint from an absolute URL discovered in
// robots.txt, a sitemap, or another text resource.
func EndpointFromURL(rawURL, source string) *model.Endpoint {
	return makeEndpoint(nil, "GET", rawURL, source)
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

func queryParams(u *url.URL) []model.Parameter {
	if u == nil || u.RawQuery == "" {
		return nil
	}
	var out []model.Parameter
	for k, vs := range u.Query() {
		p := model.Parameter{Name: k, In: "query"}
		if len(vs) > 0 {
			p.Value = vs[0]
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func pathParams(p string) []model.Parameter {
	seen := map[string]bool{}
	var out []model.Parameter
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, model.Parameter{Name: name, In: "path"})
		}
	}
	for _, m := range pathTplRe.FindAllStringSubmatch(p, -1) {
		add(m[1])
	}
	for _, m := range pathColonRe.FindAllStringSubmatch(p, -1) {
		add(m[1])
	}
	return out
}

// objectParamsAfter reads a request body object literal following a call of
// the form client("url", {...}). It returns nil when no object literal
// directly follows the URL argument.
func objectParamsAfter(content string, pos int) []model.Parameter {
	rest := strings.TrimLeft(content[pos:], " \t\r\n")
	if !strings.HasPrefix(rest, ",") {
		return nil
	}
	rest = strings.TrimLeft(rest[1:], " \t\r\n")
	if !strings.HasPrefix(rest, "{") {
		return nil
	}
	return paramsFromKeys(objectKeys(rest))
}

func paramsFromKeys(keys []string) []model.Parameter {
	out := make([]model.Parameter, 0, len(keys))
	for _, k := range keys {
		out = append(out, model.Parameter{Name: k, In: "body"})
	}
	return out
}

// objectKeys returns the top-level keys of the object literal starting at
// s[0] == '{'. Braces, brackets, and strings are tracked so nested values
// and commas inside them are ignored.
func objectKeys(s string) []string {
	if len(s) == 0 || s[0] != '{' {
		return nil
	}
	var keys []string
	depth := 0
	var quote byte
	escaped := false
	expectKey := false
	i := 0
	for i < len(s) {
		c := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == quote {
				quote = 0
			}
			i++
			continue
		}
		if expectKey {
			for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
				i++
			}
			if i < len(s) && s[i] == '}' {
				return keys
			}
			start := i
			for i < len(s) && isKeyChar(s[i]) {
				i++
			}
			key := s[start:i]
			for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			expectKey = false
			if key != "" && i < len(s) && s[i] == ':' {
				keys = append(keys, key)
				i++
			}
			continue
		}
		switch c {
		case '"', '\'', '`':
			quote = c
		case '{', '[':
			depth++
			if depth == 1 && c == '{' {
				expectKey = true
			}
		case '}', ']':
			depth--
			if depth == 0 {
				return keys
			}
		case ',':
			if depth == 1 {
				expectKey = true
			}
		}
		i++
	}
	return keys
}

func isKeyChar(c byte) bool {
	return c == '_' || c == '$' || c == '-' || c == '.' ||
		c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func parseAttrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range attrsRe.FindAllStringSubmatch(s, -1) {
		out[strings.ToLower(m[1])] = m[2]
	}
	return out
}
