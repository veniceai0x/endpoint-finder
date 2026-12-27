// Package report renders scan results as JSON or a beautified text report.
package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/veniceai0x/endpoint-finder/internal/model"
)

// JSON renders the full result as indented JSON.
func JSON(r model.Result) ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// Text renders a human-readable report with a summary and an endpoint table.
func Text(r model.Result) string {
	var b strings.Builder
	b.WriteString("endpoint-finder scan report\n")
	b.WriteString(strings.Repeat("=", 100) + "\n")
	fmt.Fprintf(&b, "Target            : %s\n", r.Target)
	fmt.Fprintf(&b, "Pages crawled     : %d\n", r.PagesCrawled)
	fmt.Fprintf(&b, "JS files analyzed : %d\n", r.JSAnalyzed)
	fmt.Fprintf(&b, "Endpoints found   : %d\n", len(r.Endpoints))
	fmt.Fprintf(&b, "Generated at      : %s\n", r.GeneratedAt)

	b.WriteString("\nMethod summary\n")
	b.WriteString(strings.Repeat("-", 100) + "\n")
	methods := model.Methods(r.Endpoints)
	keys := make([]string, 0, len(methods))
	for k := range methods {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%-8s %d\n", k, methods[k])
	}

	b.WriteString("\nEndpoints\n")
	b.WriteString(strings.Repeat("-", 100) + "\n")
	fmt.Fprintf(&b, "%-8s %-50s %-40s %s\n", "METHOD", "URL", "PARAMETERS", "SOURCE")
	b.WriteString(strings.Repeat("-", 100) + "\n")
	for _, e := range r.Endpoints {
		fmt.Fprintf(&b, "%-8s %-50s %-40s %s\n",
			e.Method,
			truncate(e.URL, 50),
			truncate(formatParams(e.Parameters), 40),
			truncate(first(e.Sources), 40),
		)
	}
	return b.String()
}

// formatParams renders parameters as name=value, marking hidden inputs.
func formatParams(ps []model.Parameter) string {
	parts := make([]string, 0, len(ps))
	for _, p := range ps {
		s := p.Name
		if p.Value != "" {
			s += "=" + p.Value
		}
		if p.Hidden {
			s += "(hidden)"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ",")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func first(s []string) string {
	if len(s) == 0 {
		return "-"
	}
	return s[0]
}
