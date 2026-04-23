package extractor

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
	"github.com/mankhn/zettrack/modules/extractor/config"
	"github.com/mankhn/zettrack/modules/extractor/internal/specialcases"
	"github.com/mankhn/zettrack/modules/extractor/internal/specialcases/reddit"
	pb "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	"golang.org/x/net/html"
)

type GRPCServer struct {
	pb.UnimplementedExtractorServiceServer
	chromePath      string
	redditExtractor *reddit.APIExtractor
}

func NewGRPCServer(cfg *config.Config) *GRPCServer {
	return &GRPCServer{
		chromePath:      cfg.ChromePath,
		redditExtractor: reddit.NewAPIExtractor(),
	}
}

func (s *GRPCServer) Extract(ctx context.Context, request *pb.ExtractRequest) (*pb.ExtractResponse, error) {
	if specialcases.IsRedditURL(request.Url) {
		htmlContent, err := s.redditExtractor.Extract(ctx, request.Url)
		if err != nil {
			log.Printf("Extract error: reddit api extraction failed: %v", err)
			return nil, fmt.Errorf("failed to extract reddit content: %w", err)
		}
		return &pb.ExtractResponse{Html: htmlContent}, nil
	}

	htmlContent, err := s.fetchWithChrome(ctx, request.Url, 5*time.Second)
	if err != nil {
		log.Printf("Extract error: failed to extract HTML: %v", err)
		return nil, fmt.Errorf("failed to extract HTML: %w", err)
	}

	// If the response looks like a Cloudflare interstitial, give the browser
	// more time to solve the JS challenge and try once more.
	if specialcases.IsCloudflareChallenge(htmlContent) {
		log.Printf("Extract: cloudflare challenge detected for %s, retrying with longer wait", request.Url)
		retried, retryErr := s.fetchWithChrome(ctx, request.Url, 20*time.Second)
		if retryErr != nil {
			log.Printf("Extract error: cloudflare retry failed: %v", retryErr)
			return nil, fmt.Errorf("failed to bypass cloudflare challenge: %w", retryErr)
		}
		if specialcases.IsCloudflareChallenge(retried) {
			log.Printf("Extract error: cloudflare challenge still present after retry for %s", request.Url)
			return nil, fmt.Errorf("cloudflare challenge could not be bypassed for %s", request.Url)
		}
		htmlContent = retried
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

// stealthUserAgent is a recent desktop Chrome UA string. Used to override the
// default headless UA so target sites (and bot-protection layers like
// Cloudflare) are less likely to flag the request as automated.
const stealthUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// fetchWithChrome navigates to rawURL with a chromedp browser configured with
// stealth-ish flags (real-looking UA, no automation banner, realistic viewport)
// and returns the rendered outer HTML. settleWait is how long to sleep after
// the body is ready, to let JS challenges / lazy content resolve.
func (s *GRPCServer) fetchWithChrome(ctx context.Context, rawURL string, settleWait time.Duration) (string, error) {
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
		chromedp.Navigate(rawURL),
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
