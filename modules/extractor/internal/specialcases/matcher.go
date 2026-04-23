package specialcases

import (
	"net/url"
	"strings"
)

func IsRedditURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return false
	}

	if host == "reddit.com" || host == "www.reddit.com" || host == "old.reddit.com" || host == "np.reddit.com" {
		return true
	}

	return strings.HasSuffix(host, ".reddit.com")
}
