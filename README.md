# endpoint-finder

Recon tool that discovers API endpoints, routes, and hidden parameters of a web
application by crawling its pages and analyzing its JavaScript bundles.

Give it a domain or URL and it will:

- Crawl same-host HTML pages, breadth-first, up to a configurable depth.
- Fetch every referenced `.js` bundle and scan it line by line for:
  - absolute URLs and quoted route paths (`/api/...`),
  - HTTP methods from `axios.get/post/...` calls and `fetch(..., {method: ...})`,
  - query parameters (`?id=`, `&token=`) and `FormData.append("field", ...)` names.
- Parse HTML forms to recover their `action`, `method`, and input names,
  including hidden fields.
- Merge everything into a deduplicated, structured endpoint list and render it
  as a beautified text report or JSON.

Use it only on systems you are authorized to test.

## Install

```bash
go build -o endpoint-finder ./cmd/endpoint-finder
```

Requires Go 1.22+. No third-party dependencies.

## Usage

```bash
# Text report to stdout
./endpoint-finder -url https://example.com

# A bare domain works too (https:// is assumed)
./endpoint-finder example.com

# JSON output to a file, deeper crawl
./endpoint-finder -url https://example.com -format json -o report.json -max-pages 200 -max-depth 5

# Self-signed TLS
./endpoint-finder -url https://internal.example.com -k
```

### Flags

| Flag         | Default          | Description                              |
| ------------ | ---------------- | ---------------------------------------- |
| `-url`       |                  | Target URL or domain (or positional arg) |
| `-max-pages` | `50`             | Maximum HTML pages to crawl              |
| `-max-js`    | `30`             | Maximum JS bundles to analyze            |
| `-max-depth` | `3`              | Maximum link depth from the seed URL     |
| `-timeout`   | `15s`            | Per-request timeout                      |
| `-format`    | `text`           | Output format: `text` or `json`          |
| `-o`         |                  | Write output to a file instead of stdout |
| `-k`         | `false`          | Skip TLS certificate verification        |

## Output

Text report:

```text
endpoint-finder scan report
====================================================================================================
Target            : https://example.com
Pages crawled     : 12
JS files analyzed : 4
Endpoints found   : 3
Generated at      : 2024-01-01T00:00:00Z

Method summary
----------------------------------------------------------------------------------------------------
GET      2
POST     1

Endpoints
----------------------------------------------------------------------------------------------------
METHOD   URL                                                PARAMETERS                SOURCE
----------------------------------------------------------------------------------------------------
GET      https://example.com/api/users                      id,limit                  https://...
POST     https://example.com/api/login                       user,pass                 https://...
```

JSON report:

```json
{
  "target": "https://example.com",
  "pages_crawled": 12,
  "js_files_analyzed": 4,
  "endpoints": [
    {
      "method": "GET",
      "url": "https://example.com/api/users",
      "path": "/api/users",
      "parameters": ["id", "limit"],
      "sources": ["https://example.com/static/app.js"]
    }
  ],
  "generated_at": "2024-01-01T00:00:00Z"
}
```

## How it works

- `internal/crawl` — same-host BFS crawler. Only links whose hostname matches
  the seed (ignoring a `www.` prefix) are followed; static assets are skipped,
  `.js` files are collected for analysis. Response bodies are size-capped.
- `internal/scan` — regex-based extraction from JS and HTML. References found
  via `axios`/`fetch` keep their real HTTP method; other URLs and route strings
  default to `GET`. Static asset paths and `node_modules` paths are filtered.
- `internal/model` — endpoint types, dedup/merge by method+URL, sorting.
- `internal/report` — indented JSON and a formatted text table.

## Limitations

- Extraction is heuristic (regular expressions), not a full JS parser, so
  heavily obfuscated or dynamically constructed URLs may be missed.
- Single-page apps that lazy-load chunks only after user interaction need a
  deeper crawl or additional entry points.
- Findings are candidates for review, not confirmed vulnerabilities.

## Tests

```bash
go test ./...
```
