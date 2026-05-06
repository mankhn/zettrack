package extractor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// fetchRedditJSON bypasses Reddit's human-verification challenge by fetching
// the URL via Reddit's public JSON API (append .json to any Reddit URL).
// It returns synthesised HTML so the rest of the pipeline (cleanupHTML) works
// without modification.
func (s *GRPCServer) fetchRedditJSON(ctx context.Context, rawURL string) (string, error) {
	jsonURL := toRedditJSONURL(rawURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jsonURL, nil)
	if err != nil {
		return "", fmt.Errorf("reddit json: build request: %w", err)
	}
	// Reddit requires a descriptive User-Agent; generic Go agents are blocked.
	req.Header.Set("User-Agent", "zettrack-extractor/1.0 (content extraction)")
	req.Header.Set("Accept", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("reddit json: HTTP GET: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("reddit json: unexpected status %d for %s", resp.StatusCode, jsonURL)
	}

	// Buffer the body so we can try two decode strategies.
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return "", fmt.Errorf("reddit json: decode body: %w", err)
	}

	// Post page → array of two listings: [post, comments].
	var listings []redditListing
	if json.Unmarshal(raw, &listings) == nil && len(listings) >= 1 {
		return redditListingsToHTML(listings), nil
	}

	// Subreddit / search page → single listing object.
	var listing redditListing
	if err := json.Unmarshal(raw, &listing); err != nil {
		return "", fmt.Errorf("reddit json: decode listing: %w", err)
	}
	return redditListingToHTML(listing), nil
}

// toRedditJSONURL rewrites any Reddit URL to its JSON API equivalent:
//
//	https://www.reddit.com/r/foo/comments/abc/title/ → https://www.reddit.com/r/foo/comments/abc/title.json?raw_json=1
func toRedditJSONURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.TrimRight(rawURL, "/") + ".json?raw_json=1"
	}
	u.Scheme = "https"
	u.Host = "www.reddit.com"
	u.Fragment = ""
	u.RawQuery = "raw_json=1"
	u.Path = strings.TrimRight(u.Path, "/") + ".json"
	return u.String()
}

type redditListing struct {
	Data struct {
		Children []struct {
			Kind string          `json:"kind"`
			Data json.RawMessage `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

type redditPostData struct {
	Title    string `json:"title"`
	Selftext string `json:"selftext"`
	Author   string `json:"author"`
	Score    int    `json:"score"`
}

type redditCommentData struct {
	Author string `json:"author"`
	Body   string `json:"body"`
	Score  int    `json:"score"`
}

// redditListingsToHTML converts a post-page response (two listings) to HTML.
func redditListingsToHTML(listings []redditListing) string {
	var sb strings.Builder
	sb.WriteString("<html><body>")

	for _, child := range listings[0].Data.Children {
		if child.Kind == "t3" {
			var p redditPostData
			if json.Unmarshal(child.Data, &p) == nil {
				sb.WriteString("<h1>" + redditEscape(p.Title) + "</h1>")
				sb.WriteString("<p>Posted by u/" + redditEscape(p.Author) + "</p>")
				if p.Selftext != "" && p.Selftext != "[deleted]" && p.Selftext != "[removed]" {
					sb.WriteString("<p>" + redditEscape(p.Selftext) + "</p>")
				}
			}
		}
	}

	if len(listings) > 1 {
		sb.WriteString("<h2>Comments</h2>")
		for _, child := range listings[1].Data.Children {
			if child.Kind == "t1" {
				var c redditCommentData
				if json.Unmarshal(child.Data, &c) == nil {
					if c.Body != "" && c.Body != "[deleted]" && c.Body != "[removed]" {
						sb.WriteString("<p>u/" + redditEscape(c.Author) + ": " + redditEscape(c.Body) + "</p>")
					}
				}
			}
		}
	}

	sb.WriteString("</body></html>")
	return sb.String()
}

// redditListingToHTML converts a subreddit / search listing to HTML.
func redditListingToHTML(listing redditListing) string {
	var sb strings.Builder
	sb.WriteString("<html><body>")
	for _, child := range listing.Data.Children {
		if child.Kind == "t3" {
			var p redditPostData
			if json.Unmarshal(child.Data, &p) == nil {
				sb.WriteString("<h2>" + redditEscape(p.Title) + "</h2>")
				sb.WriteString("<p>u/" + redditEscape(p.Author) + "</p>")
			}
		}
	}
	sb.WriteString("</body></html>")
	return sb.String()
}

// redditEscape escapes the minimal HTML special characters present in
// Reddit's plain-text / Markdown fields so they don't break the HTML
// structure we build in fetchRedditJSON.
func redditEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}
