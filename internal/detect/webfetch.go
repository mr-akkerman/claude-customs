package detect

import (
	"net/url"
	"strings"
)

// SearchQueryFromURL extracts the search terms from a search-engine results URL.
// Spec: docs/detection.md#webfetch-urls.
func SearchQueryFromURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", false
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	path := strings.ToLower(u.Path)
	var params []string
	switch {
	case strings.HasPrefix(host, "google.") || strings.Contains(host, ".google."):
		if !strings.HasPrefix(path, "/search") {
			return "", false
		}
		params = []string{"q"}
	case host == "bing.com" || strings.HasSuffix(host, ".bing.com"):
		params = []string{"q"}
	case host == "duckduckgo.com" || host == "html.duckduckgo.com" || host == "lite.duckduckgo.com":
		params = []string{"q"}
	case host == "search.brave.com":
		params = []string{"q"}
	case host == "kagi.com":
		params = []string{"q"}
	case strings.HasPrefix(host, "yandex.") || strings.HasPrefix(host, "ya.ru"):
		params = []string{"text"}
	case host == "search.yahoo.com":
		params = []string{"p"}
	case host == "startpage.com":
		params = []string{"query", "q"}
	default:
		return "", false
	}
	vals := u.Query()
	for _, p := range params {
		if q := strings.TrimSpace(vals.Get(p)); q != "" {
			return q, true
		}
	}
	return "", false
}
