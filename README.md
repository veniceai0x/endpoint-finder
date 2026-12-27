# endpoint-finder

Recon tool that discovers API endpoints, routes, and hidden parameters of a web
application by crawling its pages and analyzing its JavaScript bundles.

Give it a domain or URL and it will:

- Crawl same-host HTML pages, breadth-first, up to a configurable depth.
- Discover hidden URLs from `robots.txt` (`Disallow`/`Allow`) and
  `sitemap.xml` (including sitemap indexes) — they are reported as endpoints
  and crawled.
- Automatically discover **all** JavaScript bundles: `.js` references in page
  source (`src`, `href`, `modulepreload`) plus imports, dynamic `import()`,
  `require()`, and chunk URLs found inside other bundles — followed
  recursively.
- Scan **full page source** (including inline scripts) and every JS bundle
  line by line for:
  - absolute URLs and quoted route paths (`/api/...`),
  - HTTP methods — `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `TRACE`, `HEAD`,
    `OPTIONS` — from `axios.*` calls, `fetch(..., {method: ...})`,
    `XMLHttpRequest.open("METHOD", ...)`, generic client calls such as
    `api.patch("...")`, and URL config objects (`{url: "/api/x", method: "POST"}`),
  - URL config properties (`url:`, `uri:`, `endpoint:`, `route:`, `path:`, `api:`),
  - header parameters (`setRequestHeader`, `headers: {...}`),
  - query parameters (`?id=`, `&token=`) with example values, path template
    params (`{id}`, `:id`), `FormData.append("field", ...)` names, and JSON
    request body keys (`JSON.stringify({...})`, axios payloads).

Every parameter is reported with its **name**, an example **value** when
available, its **location** (`query`, `path`, `form`, `body`, `header`), and a
**hidden** flag for inputs not visible in the rendered page (e.g.
`type="hidden"`).
- Parse HTML forms to recover their `action`, `method`, and input names,
  including hidden fields, plus `data-*` endpoint attributes (`data-url`,
  `data-endpoint`, `data-route`, ...).
- Merge everything into a deduplicated, structured endpoint list and render it
  as a beautified text report or JSON.

Use it only on systems you are authorized to test.

## Installation & setup

### Prerequisites

- Go **1.22 or later**. Verify with:

  ```bash
  go version
  ```

- No third-party dependencies — the standard library only.

### Option 1: Build from source

```bash
git clone https://github.com/veniceai0x/endpoint-finder.git
cd endpoint-finder
go build -o endpoint-finder ./cmd/endpoint-finder
```

The binary is written to `./endpoint-finder`.

### Option 2: Install with go install

```bash
go install github.com/veniceai0x/endpoint-finder/cmd/endpoint-finder@main
```

The binary lands in your Go bin directory (`$(go env GOPATH)/bin`), which
should already be on your `PATH`.

### Verify the installation

```bash
./endpoint-finder -h
# or, with go install:
endpoint-finder -h
```

You should see the usage text and the full flag list.

## Quick start

```bash
# Scan a target and print the text report to stdout
./endpoint-finder -url https://example.com

# A bare domain works too (https:// is assumed)
./endpoint-finder example.com

# JSON report saved to a file, with a deeper crawl
./endpoint-finder -url https://example.com -max-pages 200 -max-depth 5 -format json -o report.json

# Target with a self-signed TLS certificate
./endpoint-finder -url https://internal.example.com -k
```

## Demo

### 1. Scan a target

```console
$ ./endpoint-finder -url http://127.0.0.1:8377
[*] Crawling http://127.0.0.1:8377 (max pages 50, max depth 3)
[*] Crawled 2 pages, fetched 1 JS bundles
[+] Done: 4 endpoints
```

Progress goes to stderr; the report itself goes to stdout.

### 2. Text report

```text
endpoint-finder scan report
====================================================================================================
Target            : http://127.0.0.1:8377
Pages crawled     : 2
JS files analyzed : 1
Endpoints found   : 4
Generated at      : 2024-01-01T00:00:00Z

Method summary
----------------------------------------------------------------------------------------------------
GET      2
POST     2

Endpoints
----------------------------------------------------------------------------------------------------
METHOD   URL                                                PARAMETERS                SOURCE
----------------------------------------------------------------------------------------------------
POST     http://127.0.0.1:8377/api/login                    user,pass                 http://127.0.0.1:8377/static/app.js
POST     http://127.0.0.1:8377/api/signup                   token=abc123(hidden),username  http://127.0.0.1:8377/
GET      http://127.0.0.1:8377/api/users/{id}               id,role=admin             http://127.0.0.1:8377/static/app.js
```

How to read it:

- **METHOD** — HTTP verb. Taken from `axios`/`fetch` calls when available,
  otherwise `GET`.
- **URL / PATH** — the full endpoint URL and its path.
- **PARAMETERS** — every discovered parameter as `name=value`, with `(hidden)`
  marking inputs not visible in the rendered page. Full details (location and
  hidden flag) are in the JSON output.
- **SOURCE** — the page or JS bundle the endpoint was found in.

### 3. JSON report

```console
$ ./endpoint-finder -url http://127.0.0.1:8377 -format json -o report.json
[+] Report written to report.json
```

```json
{
  "target": "http://127.0.0.1:8377",
  "pages_crawled": 2,
  "js_files_analyzed": 1,
  "endpoints": [
    {
      "method": "POST",
      "url": "http://127.0.0.1:8377/api/signup",
      "path": "/api/signup",
      "parameters": [
        {"name": "token", "value": "abc123", "in": "form", "hidden": true},
        {"name": "username", "in": "form"}
      ],
      "sources": ["http://127.0.0.1:8377/"]
    },
    {
      "method": "GET",
      "url": "http://127.0.0.1:8377/api/users/{id}",
      "path": "/api/users/{id}",
      "parameters": [
        {"name": "id", "in": "path"},
        {"name": "role", "value": "admin", "in": "query"}
      ],
      "sources": ["http://127.0.0.1:8377/static/app.js"]
    }
  ],
  "generated_at": "2024-01-01T00:00:00Z"
}
```

The JSON structure is stable and easy to feed into other tooling
(`jq`, scripts, CI jobs).

## Identifying endpoints and hidden parameters

endpoint-finder answers three questions about a target:

1. **Which API routes exist?** Every quoted path and absolute URL found in
   pages and JS bundles becomes an endpoint entry.
2. **Which HTTP method does each route use?** Methods are recovered from
   `axios.get/post/...` calls and `fetch(..., {method: ...})`; everything
   else defaults to `GET` so you can re-check it manually.
3. **Which parameters are hidden?** Query parameters (`?id=`, `&token=`),
   `FormData.append("field", ...)` names, and HTML form inputs — including
   `type="hidden"` fields — are listed per endpoint.

### Example: reading a finding

```text
POST   http://127.0.0.1:8377/api/signup   token=abc123(hidden),username   http://127.0.0.1:8377/
```

- `POST` — the form or JS call submits with POST.
- `token` — a hidden input/parameter that is not visible in the rendered
  form; worth reviewing.
- `SOURCE` — the exact page or JS bundle the finding came from, so you can
  verify it in the source.

### Tips for better identification results

- SPAs and large apps: raise coverage with `-max-pages 200 -max-depth 5`.
- More JS chunks: raise `-max-js 100`.
- Self-signed certificates: add `-k`.
- Feed results into other tooling with `-format json -o report.json`.

## Flags

| Flag         | Default          | Description                              |
| ------------ | ---------------- | ---------------------------------------- |
| `-url`       |                  | Target URL or domain (or positional arg) |
| `-max-pages` | `100`            | Maximum HTML pages to crawl              |
| `-max-js`    | `100`            | Maximum JS bundles to analyze            |
| `-max-depth` | `3`              | Maximum link depth from the seed URL     |
| `-timeout`   | `15s`            | Per-request timeout                      |
| `-format`    | `text`           | Output format: `text` or `json`          |
| `-o`         |                  | Write output to a file instead of stdout |
| `-k`         | `false`          | Skip TLS certificate verification        |

## How it works

- `internal/crawl` — same-host BFS crawler. Only links whose hostname matches
  the seed (ignoring a `www.` prefix) are followed; static assets are skipped.
  JS bundles are collected from page links and recursively from imports and
  chunk references inside pages and other bundles. `robots.txt` and
  `sitemap.xml` are fetched and their same-host URLs are recorded as locations
  and crawled. Response bodies are size-capped.
- `internal/scan` — regex-based extraction from full page source and JS.
  References found via `axios`/`fetch`/`XMLHttpRequest.open`/client verb calls
  and URL config properties keep their real HTTP method; other URLs and route
  strings default to `GET`. Static asset paths and `node_modules` paths are
  filtered. HTML forms and `data-*` attributes yield endpoints, and header
  parameters are collected from `setRequestHeader` and `headers` objects.
- `internal/model` — endpoint types, dedup/merge by method+URL, sorting.
- `internal/report` — indented JSON and a formatted text table.

## Tests

```bash
go test ./...
```

CI (GitHub Actions) runs `go vet`, `go test`, and `go build` on every push and
pull request.

## Limitations

- Extraction is heuristic (regular expressions), not a full JS parser. No
  scanner can guarantee 100% coverage: heavily obfuscated code or URLs built
  dynamically at runtime (string concatenation, encryption, runtime config)
  may still be missed.
- Single-page apps that lazy-load chunks only after user interaction need a
  deeper crawl or additional entry points.
- Findings are candidates for review, not confirmed vulnerabilities.
