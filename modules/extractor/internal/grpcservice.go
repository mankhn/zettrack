package extractor

import (
	"context"
	"strings"

	"golang.org/x/net/html"
	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
	pb "github.com/mankhn/subx/modules/extractor/proto/gen"
)

type GRPCServer struct {
	pb.UnimplementedExtractorServiceServer
}

func (s *GRPCServer) Extract(ctx context.Context, request *pb.ExtractRequest) (*pb.ExtractResponse, error) {
	var html string

	err := chromedp.Run(ctx,
		chromedp.Navigate(request.Url),
		chromedp.WaitReady("body"),
		chromedp.OuterHTML("html", &html),
	)
	if err != nil {
		return nil, err
	}

	cleaned, err := cleanupHTML(html)
	if err != nil {
		return nil, err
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
		"link[rel='preload']",
		"link[rel='prefetch']",
		"meta[http-equiv='refresh']",
	}, ",")).Remove()

	// Remove likely ad / popup / tracking blocks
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
				s.Remove()
				return
			}
		}
	})

	// Remove unnecessary attributes
	doc.Find("*").Each(func(i int, s *goquery.Selection) {
		if len(s.Nodes) == 0 {
			return
		}

		node := s.Nodes[0]
		var kept []html.Attribute

		for _, attr := range node.Attr {
			key := strings.ToLower(attr.Key)

			// Keep only useful semantic attrs
			switch key {
			case "href", "src", "alt", "title":
				kept = append(kept, attr)
			}
		}

		node.Attr = kept
	})

	cleaned, err := doc.Html()
	if err != nil {
		return "", err
	}

	return cleaned, nil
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
