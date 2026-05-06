package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
	"github.com/mankhn/zettrack/modules/extractor/config"
	pb "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	"golang.org/x/net/html"
)

type GRPCServer struct {
	pb.UnimplementedExtractorServiceServer
	chromePath      string
	flareSolverrURL string
	httpClient      *http.Client
}

func NewGRPCServer(cfg *config.Config) *GRPCServer {
	return &GRPCServer{
		chromePath:      cfg.ChromePath,
		flareSolverrURL: cfg.FlareSolverrURL,
		httpClient:      &http.Client{Timeout: 90 * time.Second},
	}
}

func (s *GRPCServer) Extract(ctx context.Context, request *pb.ExtractRequest) (*pb.ExtractResponse, error) {
	htmlContent, err := s.fetchWithChrome(ctx, request.Url, 5*time.Second)
	if err != nil {
		log.Printf("Extract error: failed to extract HTML: %v", err)
		return nil, fmt.Errorf("failed to extract HTML: %w", err)
	}

	// If the response looks like a Cloudflare interstitial, give the browser
	// more time to solve the JS challenge and try once more.
	if IsCloudflareChallenge(htmlContent) {
		log.Printf("Extract: cloudflare challenge detected for %s, retrying with longer wait", request.Url)
		retried, retryErr := s.fetchWithChrome(ctx, request.Url, 20*time.Second)
		if retryErr != nil {
			log.Printf("Extract error: cloudflare retry failed: %v", retryErr)
			return nil, fmt.Errorf("failed to bypass cloudflare challenge: %w", retryErr)
		}
		if IsCloudflareChallenge(retried) {
			// chromedp failed both attempts — fall back to FlareSolverr.
			log.Printf("Extract: falling back to FlareSolverr for %s", request.Url)
			solved, fsErr := s.fetchWithFlareSolverr(ctx, request.Url)
			if fsErr != nil {
				log.Printf("Extract error: FlareSolverr failed: %v", fsErr)
				return nil, fmt.Errorf("cloudflare challenge could not be bypassed for %s: %w", request.Url, fsErr)
			}
			htmlContent = solved
		} else {
			htmlContent = retried
		}
	}

	// Reddit serves a human-verification challenge to headless browsers.
	// Bypass it by fetching the same URL via Reddit's public JSON API.
	if IsRedditURL(request.Url) && IsRedditChallenge(htmlContent) {
		log.Printf("Extract: Reddit challenge detected for %s, falling back to JSON API", request.Url)
		jsonHTML, redditErr := s.fetchRedditJSON(ctx, request.Url)
		if redditErr != nil {
			log.Printf("Extract error: Reddit JSON API failed: %v", redditErr)
			return nil, fmt.Errorf("reddit challenge could not be bypassed for %s: %w", request.Url, redditErr)
		}
		htmlContent = jsonHTML
	}

	cleaned, err := cleanupHTML(htmlContent)
	if err != nil {
		log.Printf("Extract error: failed to clean HTML: %v", err)
		return nil, fmt.Errorf("failed to clean HTML: %w", err)
	}

	return &pb.ExtractResponse{
		Html: cleaned,
	}, nil
}

// fetchWithFlareSolverr sends the URL to a running FlareSolverr instance and
// returns the solved HTML. FlareSolverr runs its own Puppeteer+stealth browser
// that can solve Cloudflare JS challenges and Turnstile interstitials.
func (s *GRPCServer) fetchWithFlareSolverr(ctx context.Context, rawURL string) (string, error) {
	type fsRequest struct {
		Cmd        string `json:"cmd"`
		URL        string `json:"url"`
		MaxTimeout int    `json:"maxTimeout"`
	}
	type fsCookie struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	type fsSolution struct {
		Response string     `json:"response"`
		Cookies  []fsCookie `json:"cookies"`
	}
	type fsResponse struct {
		Status   string     `json:"status"`
		Message  string     `json:"message"`
		Solution fsSolution `json:"solution"`
	}

	body, err := json.Marshal(fsRequest{
		Cmd:        "request.get",
		URL:        rawURL,
		MaxTimeout: 60000,
	})
	if err != nil {
		return "", fmt.Errorf("flaresolverr: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.flareSolverrURL+"/v1", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("flaresolverr: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("flaresolverr: HTTP POST: %w", err)
	}
	defer resp.Body.Close()

	var fsResp fsResponse
	if err := json.NewDecoder(resp.Body).Decode(&fsResp); err != nil {
		return "", fmt.Errorf("flaresolverr: decode response: %w", err)
	}
	if fsResp.Status != "ok" {
		return "", fmt.Errorf("flaresolverr: status=%s message=%s", fsResp.Status, fsResp.Message)
	}
	if fsResp.Solution.Response == "" {
		return "", fmt.Errorf("flaresolverr: empty response body")
	}
	return fsResp.Solution.Response, nil
}

// stealthUserAgent is a recent desktop Chrome UA string. Used to override the
// default headless UA so target sites (and bot-protection layers like
// Cloudflare) are less likely to flag the request as automated.
const stealthUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// stealthScript masks the most common automation fingerprints that Cloudflare
// and other bot-detection layers probe via JavaScript.
const stealthScript = `
(function () {
  // Hide the webdriver flag — the single most reliable bot signal.
  Object.defineProperty(navigator, 'webdriver', { get: () => undefined });

  // Restore the window.chrome object that headless Chrome strips out.
  if (!window.chrome) {
    window.chrome = { runtime: {} };
  }

  // Prevent CDP leak via navigator.permissions.query({ name: 'notifications' }).
  const origQuery = window.navigator.permissions.query.bind(window.navigator.permissions);
  window.navigator.permissions.query = (params) =>
    params.name === 'notifications'
      ? Promise.resolve({ state: Notification.permission })
      : origQuery(params);

  // Fake a non-empty plugin list (headless has none by default).
  Object.defineProperty(navigator, 'plugins', {
    get: () => [1, 2, 3, 4, 5],
  });

  // Fake supported MIME types.
  Object.defineProperty(navigator, 'mimeTypes', {
    get: () => [{ type: 'application/pdf' }],
  });

  // Non-headless Chrome reports a real language list.
  Object.defineProperty(navigator, 'languages', {
    get: () => ['en-US', 'en'],
  });
})();
`

// fetchWithChrome navigates to rawURL with a chromedp browser configured with
// stealth-ish flags (real-looking UA, no automation banner, realistic viewport)
// and returns the rendered outer HTML. settleWait is how long to sleep after
// the body is ready, to let JS challenges / lazy content resolve.
func (s *GRPCServer) fetchWithChrome(ctx context.Context, rawURL string, settleWait time.Duration) (string, error) {
	// Hard cap on the entire Chrome operation (navigation + settle + margin).
	// Without this, a hung page blocks the gRPC server goroutine indefinitely
	// and can exhaust resources, crashing the server and failing all other callers.
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, settleWait+60*time.Second)
	defer cancel()

	allocOpts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		// Reduce automation fingerprints that bot-protection layers look for.
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("excludeSwitches", "enable-automation"),
		chromedp.Flag("disable-features", "IsolateOrigins,site-per-process,AutomationControlled"),
		chromedp.Flag("enable-automation", false),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("lang", "en-US,en"),
		chromedp.WindowSize(1920, 1080),
		chromedp.UserAgent(stealthUserAgent),
	)
	if s.chromePath != "" {
		allocOpts = append(allocOpts, chromedp.ExecPath(s.chromePath))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, allocOpts...)
	defer allocCancel()

	chromeCtx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	var htmlContent string
	err := chromedp.Run(chromeCtx,
		// Inject stealth overrides before the page loads any JS.
		chromedp.ActionFunc(func(ctx context.Context) error {
			return chromedp.Evaluate(stealthScript, nil).Do(ctx)
		}),
		chromedp.Navigate(rawURL),
		// Re-apply stealth overrides after navigation (Cloudflare checks on DOMContentLoaded).
		chromedp.ActionFunc(func(ctx context.Context) error {
			return chromedp.Evaluate(stealthScript, nil).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.Sleep(settleWait),
		chromedp.OuterHTML("html", &htmlContent),
	)
	if err != nil {
		return "", err
	}
	return htmlContent, nil
}

func cleanupHTML(raw string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return "", err
	}

	// Remove obviously useless / noisy nodes
	doc.Find(strings.Join([]string{
		"head",
		"header",
		"script",
		"style",
		"noscript",
		"iframe",
		"svg",
		"canvas",
		"form",
		"input",
		"button",
		"select",
		"textarea",
		"footer",
		"nav",
		"aside",
		"link",
		"meta",
		"img",
		"picture",
		"video",
		"audio",
		"source",
		"object",
		"embed",
		"br",
	}, ",")).Remove()

	// Remove HTML comments
	doc.Find("*").Contents().Each(func(i int, s *goquery.Selection) {
		if len(s.Nodes) > 0 && s.Nodes[0].Type == html.CommentNode {
			s.Remove()
		}
	})

	// Remove likely ad / popup / tracking blocks
	var toRemove []*goquery.Selection
	doc.Find("*").Each(func(i int, s *goquery.Selection) {
		if len(s.Nodes) == 0 {
			return
		}

		class, _ := s.Attr("class")
		id, _ := s.Attr("id")
		role, _ := s.Attr("role")

		text := strings.ToLower(class + " " + id + " " + role)

		adWords := []string{
			"ad", "ads", "advert", "advertisement", "banner",
			"popup", "modal", "cookie", "consent", "tracking",
			"social", "share", "sidebar", "promo", "sponsor",
			"subscribe", "newsletter",
		}

		for _, w := range adWords {
			if containsWord(text, w) {
				toRemove = append(toRemove, s)
				return
			}
		}
	})
	for _, s := range toRemove {
		s.Remove()
	}

	// Remove hidden elements
	doc.Find("[hidden], [aria-hidden='true'], [style*='display:none'], [style*='display: none']").Remove()

	// Remove all empty elements (no text content)
	doc.Find("*").Each(func(i int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "" {
			s.Remove()
		}
	})

	// Remove ALL attributes — keep href on anchors for context
	doc.Find("*").Each(func(i int, s *goquery.Selection) {
		if len(s.Nodes) == 0 {
			return
		}
		node := s.Nodes[0]
		if node.Data == "a" {
			href, exists := s.Attr("href")
			node.Attr = nil
			if exists && href != "" && href != "#" && !strings.HasPrefix(href, "javascript:") {
				node.Attr = []html.Attribute{{Key: "href", Val: href}}
			}
		} else {
			node.Attr = nil
		}
	})

	// Unwrap meaningless wrapper tags — keep their children, drop the tag
	wrapperTags := []string{"div", "span", "ul", "ol", "li", "section", "i", "b", "strong", "em"}
	for _, tag := range wrapperTags {
		doc.Find(tag).Each(func(i int, s *goquery.Selection) {
			s.ReplaceWithSelection(s.Contents())
		})
	}

	// Unwrap anchors that have no href (already stripped above)
	doc.Find("a").Each(func(i int, s *goquery.Selection) {
		if _, exists := s.Attr("href"); !exists {
			s.ReplaceWithSelection(s.Contents())
		}
	})

	// If a main content area exists, use only that
	if main := doc.Find("main, article, [role='main']"); main.Length() > 0 {
		html, err := main.First().Html()
		if err != nil {
			return "", err
		}
		return collapseWhitespace(html), nil
	}

	cleaned, err := doc.Html()
	if err != nil {
		return "", err
	}

	return collapseWhitespace(cleaned), nil
}

var reWhitespace = regexp.MustCompile(`[\s\n\r\t]+`)

func collapseWhitespace(s string) string {
	s = reWhitespace.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "> <", "><")
	return strings.TrimSpace(s)
}

func containsWord(s, word string) bool {
	s = strings.ToLower(s)
	word = strings.ToLower(word)

	if s == word {
		return true
	}

	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == ':' || r == ';' || r == ',' || r == '.'
	}) {
		if part == word {
			return true
		}
	}
	return false
}
