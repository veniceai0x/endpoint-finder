// Package webutil holds small URL and path helpers shared by the crawler
// and the scanners.
package webutil

import (
	"path"
	"strings"
)

var staticExt = map[string]bool{
	".css": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".svg": true, ".ico": true, ".webp": true, ".woff": true, ".woff2": true,
	".ttf": true, ".eot": true, ".map": true, ".js": true, ".pdf": true,
	".zip": true, ".mp4": true, ".mp3": true,
}

// IsStaticPath reports whether p points to a static asset by extension.
func IsStaticPath(p string) bool {
	return staticExt[strings.ToLower(path.Ext(p))]
}

// IsJSPath reports whether p looks like a JavaScript file.
func IsJSPath(p string) bool {
	return strings.HasSuffix(strings.ToLower(p), ".js")
}

// NormalizeHost lowercases a hostname and ignores a leading "www.".
func NormalizeHost(h string) string {
	return strings.TrimPrefix(strings.ToLower(h), "www.")
}
