package model

import "testing"

func TestMergeDeduplicates(t *testing.T) {
	all := map[string]*Endpoint{}
	Merge(all, []Endpoint{
		{Method: "GET", URL: "https://example.com/a", Path: "/a", Parameters: []Parameter{{Name: "id", In: "query"}}, Sources: []string{"app.js"}},
	})
	Merge(all, []Endpoint{
		{Method: "GET", URL: "https://example.com/a", Path: "/a", Parameters: []Parameter{{Name: "limit", In: "query"}, {Name: "id", Value: "7", In: "query"}}, Sources: []string{"other.js"}},
		{Method: "POST", URL: "https://example.com/a", Path: "/a"},
	})
	if len(all) != 2 {
		t.Fatalf("expected 2 endpoints (GET and POST), got %d", len(all))
	}
	get := all["GET https://example.com/a"]
	if len(get.Parameters) != 2 || get.Parameters[0].Name != "id" || get.Parameters[1].Name != "limit" {
		t.Errorf("parameters not unioned by name: %+v", get.Parameters)
	}
	if get.Parameters[0].Value != "7" {
		t.Errorf("example value not merged: %+v", get.Parameters[0])
	}
	if len(get.Sources) != 2 {
		t.Errorf("sources not unioned: %v", get.Sources)
	}
}

func TestMergeParametersHidden(t *testing.T) {
	out := MergeParameters(
		[]Parameter{{Name: "token", In: "form"}},
		[]Parameter{{Name: "token", Value: "abc", In: "form", Hidden: true}},
	)
	if len(out) != 1 || !out[0].Hidden || out[0].Value != "abc" {
		t.Errorf("hidden flag and value not merged: %+v", out)
	}
}
