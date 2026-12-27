// Command endpoint-finder crawls a target web application and reports API
// endpoints, routes, and hidden parameters found in its pages and JS bundles.
package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/veniceai0x/endpoint-finder/internal/crawl"
	"github.com/veniceai0x/endpoint-finder/internal/model"
	"github.com/veniceai0x/endpoint-finder/internal/report"
	"github.com/veniceai0x/endpoint-finder/internal/scan"
)

func main() {
	urlFlag := flag.String("url", "", "target URL or domain")
	maxPages := flag.Int("max-pages", 100, "maximum HTML pages to crawl")
	maxJS := flag.Int("max-js", 100, "maximum JS bundles to analyze")
	maxDepth := flag.Int("max-depth", 3, "maximum link depth from the seed URL")
	timeout := flag.Duration("timeout", 15*time.Second, "per-request timeout")
	format := flag.String("format", "text", "output format: text or json")
	out := flag.String("o", "", "write output to this file instead of stdout")
	insecure := flag.Bool("k", false, "skip TLS certificate verification")
	_ = flag.CommandLine.Parse(normalizeArgs(flag.CommandLine, os.Args[1:]))

	target := *urlFlag
	if target == "" && flag.NArg() > 0 {
		target = flag.Arg(0)
	}
	if target == "" {
		fmt.Fprintln(os.Stderr, "usage: endpoint-finder -url https://example.com [options]")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if !strings.Contains(target, "://") {
		target = "https://" + target
	}

	transport := &http.Transport{}
	if *insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	client := &http.Client{Timeout: *timeout, Transport: transport}

	fmt.Fprintf(os.Stderr, "[*] Crawling %s (max pages %d, max depth %d)\n", target, *maxPages, *maxDepth)
	crawled, err := crawl.Crawl(target, crawl.Options{
		MaxPages: *maxPages,
		MaxJS:    *maxJS,
		MaxDepth: *maxDepth,
		Client:   client,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "[-] crawl failed:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "[*] Crawled %d pages, fetched %d JS bundles\n", len(crawled.Pages), len(crawled.JS))

	merged := map[string]*model.Endpoint{}
	for _, p := range crawled.Pages {
		model.Merge(merged, scan.AnalyzeHTML(p.URL, p.URL, p.Body))
		model.Merge(merged, scan.AnalyzeJS(p.URL, p.URL, p.Body))
	}
	for _, j := range crawled.JS {
		model.Merge(merged, scan.AnalyzeJS(j.URL, j.URL, j.Body))
	}
	for _, loc := range crawled.Locations {
		if e := scan.EndpointFromURL(loc, "robots.txt/sitemap"); e != nil {
			model.Merge(merged, []model.Endpoint{*e})
		}
	}
	eps := make([]model.Endpoint, 0, len(merged))
	for _, e := range merged {
		eps = append(eps, *e)
	}
	model.Sort(eps)

	result := model.Result{
		Target:       target,
		PagesCrawled: len(crawled.Pages),
		JSAnalyzed:   len(crawled.JS),
		Endpoints:    eps,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	var output []byte
	switch *format {
	case "json":
		output, err = report.JSON(result)
	case "text", "":
		output = []byte(report.Text(result))
	default:
		fmt.Fprintln(os.Stderr, "[-] unknown format:", *format)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "[-] render failed:", err)
		os.Exit(1)
	}

	if *out != "" {
		if err := os.WriteFile(*out, output, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "[-] write failed:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "[+] Report written to", *out)
	} else {
		fmt.Println(string(output))
	}
	fmt.Fprintf(os.Stderr, "[+] Done: %d endpoints\n", len(eps))
}

// normalizeArgs moves positional arguments after all flags so flags work in
// any position, e.g. "endpoint-finder example.com -format json".
func normalizeArgs(fs *flag.FlagSet, args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && flagNeedsValue(fs, name) && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func flagNeedsValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return false
	}
	if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
		return false
	}
	return true
}
