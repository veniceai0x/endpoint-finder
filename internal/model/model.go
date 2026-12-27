// Package model defines the scan result types shared by the crawler,
// scanners, and report renderers.
package model

import "sort"

// Parameter is a discovered input to an endpoint. In is one of query, path,
// form, or body. Hidden marks inputs that are not visible in the rendered
// page, such as hidden form fields.
type Parameter struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	In     string `json:"in"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Endpoint is a discovered API route with its HTTP method and parameters.
type Endpoint struct {
	Method     string      `json:"method"`
	URL        string      `json:"url"`
	Path       string      `json:"path"`
	Parameters []Parameter `json:"parameters,omitempty"`
	Sources    []string    `json:"sources,omitempty"`
}

// Result is the complete output of a scan.
type Result struct {
	Target       string     `json:"target"`
	PagesCrawled int        `json:"pages_crawled"`
	JSAnalyzed   int        `json:"js_files_analyzed"`
	Endpoints    []Endpoint `json:"endpoints"`
	GeneratedAt  string     `json:"generated_at"`
}

// Merge adds endpoints into all, deduplicating by method+URL and unioning
// parameters (by name) and sources.
func Merge(all map[string]*Endpoint, eps []Endpoint) {
	for _, e := range eps {
		k := e.Method + " " + e.URL
		cur, ok := all[k]
		if !ok {
			cur = &Endpoint{Method: e.Method, URL: e.URL, Path: e.Path}
			all[k] = cur
		}
		cur.Parameters = MergeParameters(cur.Parameters, e.Parameters)
		cur.Sources = union(cur.Sources, e.Sources)
	}
}

// MergeParameters unions two parameter lists by name, keeping example values
// and OR-ing the hidden flag.
func MergeParameters(a, b []Parameter) []Parameter {
	byName := make(map[string]Parameter, len(a)+len(b))
	for _, p := range a {
		byName[p.Name] = p
	}
	for _, p := range b {
		if cur, ok := byName[p.Name]; ok {
			if cur.Value == "" {
				cur.Value = p.Value
			}
			cur.Hidden = cur.Hidden || p.Hidden
			if cur.In == "" {
				cur.In = p.In
			}
			byName[p.Name] = cur
		} else {
			byName[p.Name] = p
		}
	}
	out := make([]Parameter, 0, len(byName))
	for _, p := range byName {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func union(a, b []string) []string {
	set := make(map[string]bool, len(a)+len(b))
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		set[s] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Sort orders endpoints by path, then method.
func Sort(eps []Endpoint) {
	sort.Slice(eps, func(i, j int) bool {
		if eps[i].Path != eps[j].Path {
			return eps[i].Path < eps[j].Path
		}
		return eps[i].Method < eps[j].Method
	})
}

// Methods counts endpoints per HTTP method.
func Methods(eps []Endpoint) map[string]int {
	counts := map[string]int{}
	for _, e := range eps {
		counts[e.Method]++
	}
	return counts
}
