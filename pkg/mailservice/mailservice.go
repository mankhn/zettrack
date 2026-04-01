package mailerserver

import (
	"bytes"
	"crypto/tls"
	_ "embed"
	"fmt"
	"html/template"

	"gopkg.in/gomail.v2"
	"gopkg.in/yaml.v3"
)

//go:embed templates.yaml
var DefaultTemplates []byte

type Config struct {
	Host     string
	Username string
	Password string
}

type EmailType int

const (
	EmailTypeTo  EmailType = 0
	EmailTypeCC  EmailType = 1
	EmailTypeBCC EmailType = 2
)

type EmailAddress struct {
	Name  string
	Email string
	Type  EmailType
}

// EmailTemplate represents a YAML email template with subject, html and text bodies.
type EmailTemplate struct {
	Name    string `yaml:"name"`
	Subject string `yaml:"subject"`
	HTML    string `yaml:"html"`
	Text    string `yaml:"text"`
}

type Input struct {
	Emails   []EmailAddress
	Template string
	Data     map[string]string
}

type MailService struct {
	dialer    *gomail.Dialer
	Config    Config
	templates map[string]*EmailTemplate
	htmlTmpl  *template.Template
	textTmpl  *template.Template
}

func New(config Config, templateData ...[]byte) (*MailService, error) {
	dialer := gomail.NewDialer(config.Host, 587, config.Username, config.Password)
	dialer.TLSConfig = &tls.Config{InsecureSkipVerify: true}

	data := DefaultTemplates
	if len(templateData) > 0 && templateData[0] != nil {
		data = templateData[0]
	}

	templates, htmlTmpl, textTmpl, err := loadTemplates(data)
	if err != nil {
		return nil, fmt.Errorf("failed to load templates: %w", err)
	}

	return &MailService{
		Config:    config,
		dialer:    dialer,
		templates: templates,
		htmlTmpl:  htmlTmpl,
		textTmpl:  textTmpl,
	}, nil
}

// loadTemplates reads a single YAML file containing a list of email templates
// and pre-compiles html/text Go templates for each entry.
func loadTemplates(data []byte) (map[string]*EmailTemplate, *template.Template, *template.Template, error) {
	var list []EmailTemplate
	if err := yaml.Unmarshal(data, &list); err != nil {
		return nil, nil, nil, fmt.Errorf("failed to parse templates file: %w", err)
	}

	if len(list) == 0 {
		return nil, nil, nil, fmt.Errorf("no templates found")
	}

	templates := make(map[string]*EmailTemplate, len(list))
	htmlTmpl := template.New("html").Funcs(template.FuncMap{
		"safeHTML": func(s string) template.HTML { return template.HTML(s) },
	})
	textTmpl := template.New("text")

	for i := range list {
		et := &list[i]
		if et.Name == "" {
			return nil, nil, nil, fmt.Errorf("template at index %d is missing a name", i)
		}

		templates[et.Name] = et

		if et.HTML != "" {
			if _, err := htmlTmpl.New(et.Name).Parse(et.HTML); err != nil {
				return nil, nil, nil, fmt.Errorf("failed to parse HTML template %s: %w", et.Name, err)
			}
		}
		if et.Text != "" {
			if _, err := textTmpl.New(et.Name).Parse(et.Text); err != nil {
				return nil, nil, nil, fmt.Errorf("failed to parse text template %s: %w", et.Name, err)
			}
		}
	}

	return templates, htmlTmpl, textTmpl, nil
}

// TemplateNames returns all loaded template names.
func (s *MailService) TemplateNames() []string {
	names := make([]string, 0, len(s.templates))
	for name := range s.templates {
		names = append(names, name)
	}
	return names
}

func (s *MailService) Send(i Input) error {
	et, ok := s.templates[i.Template]
	if !ok {
		return fmt.Errorf("unknown template: %s", i.Template)
	}

	// Build and send the email
	m := gomail.NewMessage()
	m.SetHeader("From", s.Config.Username)

	// Categorize emails by type
	var to, cc, bcc []string
	for _, e := range i.Emails {
		addr := m.FormatAddress(e.Email, e.Name)
		switch e.Type {
		case EmailTypeCC:
			cc = append(cc, addr)
		case EmailTypeBCC:
			bcc = append(bcc, addr)
		default:
			to = append(to, addr)
		}
	}

	m.SetHeader("To", to...)

	if len(cc) > 0 {
		m.SetHeader("Cc", cc...)
	}
	if len(bcc) > 0 {
		m.SetHeader("Bcc", bcc...)
	}

	m.SetHeader("Subject", et.Subject)

	// Render HTML body
	if et.HTML != "" {
		var buf bytes.Buffer
		if err := s.htmlTmpl.ExecuteTemplate(&buf, i.Template, i.Data); err != nil {
			return fmt.Errorf("failed to render HTML template: %w", err)
		}
		m.SetBody("text/html", buf.String())
	}

	// Render plain text alternative
	if et.Text != "" {
		var buf bytes.Buffer
		if err := s.textTmpl.ExecuteTemplate(&buf, i.Template, i.Data); err != nil {
			return fmt.Errorf("failed to render text template: %w", err)
		}
		if et.HTML != "" {
			m.AddAlternative("text/plain", buf.String())
		} else {
			m.SetBody("text/plain", buf.String())
		}
	}

	return s.dialer.DialAndSend(m)
}
