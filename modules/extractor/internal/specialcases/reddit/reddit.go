package reddit

import (
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// browserUserAgents is a small pool of recent, real-world desktop browser UAs.
// We pick one per request so traffic looks less uniform.
var browserUserAgents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:125.0) Gecko/20100101 Firefox/125.0",
}

type APIExtractor struct {
	httpClient *http.Client
	rng        *rand.Rand
}

func NewAPIExtractor() *APIExtractor {
	jar, _ := cookiejar.New(nil)
	return &APIExtractor{
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
			Jar:     jar,
		},
		rng: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

type listingResponse struct {
	Data struct {
		Children []struct {
			Kind string   `json:"kind"`
			Data postData `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

type postData struct {
	Title     string `json:"title"`
	SelfText  string `json:"selftext"`
	Author    string `json:"author"`
	Subreddit string `json:"subreddit"`
	Permalink string `json:"permalink"`
	URL       string `json:"url"`
}

type commentNode struct {
	Kind string      `json:"kind"`
	Data commentData `json:"data"`
}

type commentData struct {
	Author string `json:"author"`
	Body   string `json:"body"`
}

type commentListing struct {
	Data struct {
		Children []commentNode `json:"children"`
	} `json:"data"`
}

func (e *APIExtractor) Extract(ctx context.Context, rawURL string) (string, error) {
	apiURL, err := buildAPIURL(rawURL)
	if err != nil {
		return "", err
	}

	ua := browserUserAgents[e.rng.Intn(len(browserUserAgents))]

	// First, hit the HTML page once to pick up Reddit's anti-bot cookies.
	// Subsequent requests reuse those cookies via the shared cookie jar.
	if warmupURL, err := buildWarmupURL(rawURL); err == nil {
		if warmReq, err := http.NewRequestWithContext(ctx, http.MethodGet, warmupURL, nil); err == nil {
			applyBrowserHeaders(warmReq, ua, "")
			if warmResp, err := e.httpClient.Do(warmReq); err == nil {
				io.Copy(io.Discard, warmResp.Body)
				warmResp.Body.Close()
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed creating reddit request: %w", err)
	}
	applyBrowserHeaders(req, ua, "https://www.google.com/")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed calling reddit api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed reading reddit response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("reddit api returned status %d", resp.StatusCode)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "json") {
		return "", fmt.Errorf("reddit api returned non-json content-type %q (likely a bot challenge)", contentType)
	}

	// Reddit returns either:
	//   - a JSON array [postListing, commentListing] for comment threads
	//   - a single JSON object {kind:"Listing", data:{children:[...]}} for
	//     subreddits, user pages, /top, /new, etc.
	trimmed := strings.TrimLeft(string(body), " \t\r\n")
	if strings.HasPrefix(trimmed, "{") {
		return renderListing(body)
	}

	var payload []json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("failed decoding reddit api response: %w", err)
	}

	if len(payload) == 0 {
		return "", fmt.Errorf("reddit api returned empty payload")
	}

	var postListing listingResponse
	if err := json.Unmarshal(payload[0], &postListing); err != nil {
		return "", fmt.Errorf("failed decoding reddit post listing: %w", err)
	}

	if len(postListing.Data.Children) == 0 {
		return "", fmt.Errorf("reddit api returned no post children")
	}

	post := postListing.Data.Children[0].Data

	var b strings.Builder
	b.WriteString("<article>")
	b.WriteString("<h1>")
	b.WriteString(stdhtml.EscapeString(post.Title))
	b.WriteString("</h1>")
	b.WriteString("<p>")
	b.WriteString("<strong>Subreddit:</strong> r/")
	b.WriteString(stdhtml.EscapeString(post.Subreddit))
	b.WriteString(" | <strong>Author:</strong> ")
	b.WriteString(stdhtml.EscapeString(post.Author))
	b.WriteString("</p>")

	if strings.TrimSpace(post.SelfText) != "" {
		b.WriteString("<section><h2>Post</h2><p>")
		b.WriteString(formatPlainText(post.SelfText))
		b.WriteString("</p></section>")
	}

	if strings.TrimSpace(post.URL) != "" {
		b.WriteString("<p><a href=\"")
		b.WriteString(stdhtml.EscapeString(post.URL))
		b.WriteString("\">External Link</a></p>")
	}

	if strings.TrimSpace(post.Permalink) != "" {
		b.WriteString("<p><a href=\"https://www.reddit.com")
		b.WriteString(stdhtml.EscapeString(post.Permalink))
		b.WriteString("\">View on Reddit</a></p>")
	}

	if len(payload) > 1 {
		comments, err := extractTopLevelComments(payload[1])
		if err == nil && len(comments) > 0 {
			b.WriteString("<section><h2>Top Comments</h2><ul>")
			for _, c := range comments {
				b.WriteString("<li><p><strong>")
				b.WriteString(stdhtml.EscapeString(c.Author))
				b.WriteString("</strong></p><p>")
				b.WriteString(formatPlainText(c.Body))
				b.WriteString("</p></li>")
			}
			b.WriteString("</ul></section>")
		}
	}

	b.WriteString("</article>")

	return b.String(), nil
}

// applyBrowserHeaders sets a set of headers that closely mimic what a real
// Chromium-based browser would send when navigating to a Reddit URL. This
// significantly reduces the chance of hitting Reddit's "Prove your humanity"
// challenge that targets generic Go HTTP clients.
func applyBrowserHeaders(req *http.Request, userAgent, referer string) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Accept-Encoding", "identity") // disable gzip so net/http doesn't have to decode
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	req.Header.Set("DNT", "1")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-User", "?1")
	req.Header.Set("Sec-Ch-Ua", `"Chromium";v="124", "Google Chrome";v="124", "Not-A.Brand";v="99"`)
	req.Header.Set("Sec-Ch-Ua-Mobile", "?0")
	req.Header.Set("Sec-Ch-Ua-Platform", `"macOS"`)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
}

// renderListing renders a Reddit listing endpoint (subreddit page, user page,
// /top, /new, search, etc.) where the top-level JSON is a single Listing object.
func renderListing(body []byte) (string, error) {
	var listing listingResponse
	if err := json.Unmarshal(body, &listing); err != nil {
		return "", fmt.Errorf("failed decoding reddit listing: %w", err)
	}
	if len(listing.Data.Children) == 0 {
		return "", fmt.Errorf("reddit api returned empty listing")
	}

	var b strings.Builder
	b.WriteString("<article><h1>Reddit Listing</h1><ul>")
	for i, child := range listing.Data.Children {
		if i >= 25 {
			break
		}
		p := child.Data
		b.WriteString("<li><p><strong>")
		b.WriteString(stdhtml.EscapeString(p.Title))
		b.WriteString("</strong></p>")
		b.WriteString("<p>r/")
		b.WriteString(stdhtml.EscapeString(p.Subreddit))
		b.WriteString(" &middot; u/")
		b.WriteString(stdhtml.EscapeString(p.Author))
		b.WriteString("</p>")
		if strings.TrimSpace(p.SelfText) != "" {
			b.WriteString("<p>")
			b.WriteString(formatPlainText(p.SelfText))
			b.WriteString("</p>")
		}
		if strings.TrimSpace(p.Permalink) != "" {
			b.WriteString("<p><a href=\"https://www.reddit.com")
			b.WriteString(stdhtml.EscapeString(p.Permalink))
			b.WriteString("\">View on Reddit</a></p>")
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul></article>")
	return b.String(), nil
}

func extractTopLevelComments(raw json.RawMessage) ([]commentData, error) {
	var commentsListing commentListing
	if err := json.Unmarshal(raw, &commentsListing); err != nil {
		return nil, err
	}

	comments := make([]commentData, 0, len(commentsListing.Data.Children))
	for _, child := range commentsListing.Data.Children {
		if child.Kind != "t1" {
			continue
		}
		if strings.TrimSpace(child.Data.Body) == "" {
			continue
		}
		comments = append(comments, child.Data)
		if len(comments) >= 5 {
			break
		}
	}

	return comments, nil
}

func formatPlainText(v string) string {
	escaped := stdhtml.EscapeString(strings.TrimSpace(v))
	return strings.ReplaceAll(escaped, "\n", "<br>")
}

// buildAPIURL converts a reddit URL into the JSON endpoint on old.reddit.com,
// which historically applies looser bot detection than www.reddit.com.
func buildAPIURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid url: %w", err)
	}

	if parsed.Host == "" {
		return "", fmt.Errorf("invalid url: missing host")
	}

	parsed.Scheme = "https"
	parsed.Host = "old.reddit.com"

	path := strings.TrimSuffix(parsed.Path, "/")
	if !strings.HasSuffix(path, ".json") {
		path += ".json"
	}
	if path == ".json" {
		path = "/.json"
	}
	parsed.Path = path

	query := parsed.Query()
	query.Set("raw_json", "1")
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

// buildWarmupURL returns the canonical HTML URL we hit first to collect cookies.
func buildWarmupURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	parsed.Scheme = "https"
	parsed.Host = "www.reddit.com"
	parsed.RawQuery = ""
	return parsed.String(), nil
}
