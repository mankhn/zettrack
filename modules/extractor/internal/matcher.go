package extractor

import (
	"net/url"
	"strings"
)

// cloudflareMarkers are case-insensitive substrings that strongly indicate
// the response is a Cloudflare interstitial / bot-challenge page rather than
// the real content. We require at least one strong marker (or two weak ones)
// to consider the page a challenge.
var cloudflareStrongMarkers = []string{
	"performing security verification",
	"checking your browser before accessing",
	"just a moment...",
	"cf-browser-verification",
	"cf-challenge-running",
	"__cf_chl_",
	"/cdn-cgi/challenge-platform/",
	"attention required! | cloudflare",
}

var cloudflareWeakMarkers = []string{
	"cloudflare",
	"ray id:",
}

// IsCloudflareChallenge returns true if the given HTML looks like a Cloudflare
// bot-challenge / verification interstitial instead of real page content.
func IsCloudflareChallenge(htmlContent string) bool {
	if htmlContent == "" {
		return false
	}

	lower := strings.ToLower(htmlContent)

	for _, m := range cloudflareStrongMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}

	// Require both weak markers together (e.g. "cloudflare" AND "ray id:") to
	// avoid false positives on pages that just happen to mention Cloudflare.
	weakHits := 0
	for _, m := range cloudflareWeakMarkers {
		if strings.Contains(lower, m) {
			weakHits++
		}
	}
	if weakHits >= len(cloudflareWeakMarkers) && len(lower) < 4096 {
		// Short page that mentions both "cloudflare" and "ray id:" — almost
		// certainly an interstitial, not real content.
		return true
	}

	return false
}

// redditChallengeMarkers are substrings that identify Reddit's human-verification
// challenge page. This is Reddit's own bot protection, separate from Cloudflare.
var redditChallengeMarkers = []string{
	"prove your humanity",
	"complete the challenge below",
	"not for bots",
}

// IsRedditChallenge returns true if the HTML is Reddit's human-verification
// challenge instead of real post/listing content.
func IsRedditChallenge(htmlContent string) bool {
	if htmlContent == "" {
		return false
	}
	lower := strings.ToLower(htmlContent)
	for _, m := range redditChallengeMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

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
