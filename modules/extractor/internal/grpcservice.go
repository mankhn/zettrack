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

	var htmlContent string

	// Create a chromedp allocator that works with chromium-browser as well as google-chrome
	allocOpts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("headless", true),
	)
	if s.chromePath != "" {
		allocOpts = append(allocOpts, chromedp.ExecPath(s.chromePath))
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, allocOpts...)
	defer allocCancel()

	// Create a chromedp browser context (the gRPC ctx is not a chromedp context)
	chromeCtx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	err := chromedp.Run(chromeCtx,
		chromedp.Navigate(request.Url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(5*time.Second),
		chromedp.OuterHTML("html", &htmlContent),
	)
	if err != nil {
		log.Printf("Extract error: failed to extract HTML: %v", err)
		return nil, fmt.Errorf("failed to extract HTML: %w", err)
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
