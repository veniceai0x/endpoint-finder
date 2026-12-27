package model

import "testing"

func TestMergeDeduplicates(t *testing.T) {
	all := map[string]*Endpoint{}
	Merge(all, []Endpoint{
		{Method: "GET", URL: "https://example.com/a", Path: "/a", Parameters: []string{"id"}, Sources: []string{"app.js"}},
	})
	Merge(all, []Endpoint{
		{Method: "GET", URL: "https://example.com/a", Path: "/a", Parameters: []string{"limit"}, Sources: []string{"other.js"}},
		{Method: "POST", URL: "https://example.com/a", Path: "/a"},
	})
	if len(all) != 2 {
		t.Fatalf("expected 2 endpoints (GET and POST), got %d", len(all))
	}
	get := all["GET https://example.com/a"]
	if len(get.Parameters) != 2 || get.Parameters[0] != "id" || get.Parameters[1] != "limit" {
		t.Errorf("parameters not unioned: %v", get.Parameters)
	}
	if len(get.Sources) != 2 {
		t.Errorf("sources not unioned: %v", get.Sources)
	}
}
