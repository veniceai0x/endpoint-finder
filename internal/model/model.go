// Package model defines the scan result types shared by the crawler,
// scanners, and report renderers.
package model

import "sort"

// Endpoint is a discovered API route with its HTTP method and parameters.
type Endpoint struct {
	Method     string   `json:"method"`
	URL        string   `json:"url"`
	Path       string   `json:"path"`
	Parameters []string `json:"parameters,omitempty"`
	Sources    []string `json:"sources,omitempty"`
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
// parameters and sources.
func Merge(all map[string]*Endpoint, eps []Endpoint) {
	for _, e := range eps {
		k := e.Method + " " + e.URL
		cur, ok := all[k]
		if !ok {
			cur = &Endpoint{Method: e.Method, URL: e.URL, Path: e.Path}
			all[k] = cur
		}
		cur.Parameters = union(cur.Parameters, e.Parameters)
		cur.Sources = union(cur.Sources, e.Sources)
	}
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
