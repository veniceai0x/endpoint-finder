package main

import (
	"flag"
	"reflect"
	"testing"
	"time"
)

func testFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.String("url", "", "")
	fs.Int("max-pages", 100, "")
	fs.Int("max-js", 100, "")
	fs.Int("max-depth", 3, "")
	fs.Duration("timeout", 15*time.Second, "")
	fs.String("format", "text", "")
	fs.String("o", "", "")
	fs.Bool("k", false, "")
	return fs
}

func TestNormalizeArgs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"flag after positional", []string{"example.com", "-format", "json"}, []string{"-format", "json", "example.com"}},
		{"flags before positional", []string{"-url", "example.com", "-k"}, []string{"-url", "example.com", "-k"}},
		{"bool flag does not consume next", []string{"-k", "example.com", "-o", "out.json"}, []string{"-k", "-o", "out.json", "example.com"}},
		{"value flag keeps value", []string{"-max-pages", "10", "example.com"}, []string{"-max-pages", "10", "example.com"}},
		{"double dash equals", []string{"example.com", "--format=json"}, []string{"--format=json", "example.com"}},
		{"double dash separator", []string{"--", "example.com"}, []string{"example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeArgs(testFlagSet(), tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("normalizeArgs(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestFlagsAfterPositionalAreParsed(t *testing.T) {
	fs := testFlagSet()
	if err := fs.Parse(normalizeArgs(fs, []string{"example.com", "-format", "json", "-max-pages", "5"})); err != nil {
		t.Fatal(err)
	}
	if got := fs.Lookup("format").Value.String(); got != "json" {
		t.Errorf("format = %s, want json", got)
	}
	if got := fs.Lookup("max-pages").Value.String(); got != "5" {
		t.Errorf("max-pages = %s, want 5", got)
	}
	if len(fs.Args()) != 1 || fs.Arg(0) != "example.com" {
		t.Errorf("positional args = %v, want [example.com]", fs.Args())
	}
}
