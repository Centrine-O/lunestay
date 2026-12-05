// Package mail renders and sends the transactional emails accounts need.
// Everything goes through the Mailer interface so development uses Mailpit,
// tests use Memory, and production swaps in a provider without touching the
// calling code.
package mail

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"sync"
)

//go:embed templates/*.html
var templatesFS embed.FS

// Message is one email.
type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
}

// Mailer sends messages.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// subjects keeps the subject line next to its template name.
var subjects = map[string]string{
	"verify_email":     "Verify your Lunestay email",
	"reset_password":   "Reset your Lunestay password",
	"password_changed": "Your Lunestay password was changed",
	"signup_attempt":   "Someone tried to sign up with your email",
}

var (
	templatesOnce sync.Once
	templates     *template.Template
	templatesErr  error
)

func load() (*template.Template, error) {
	templatesOnce.Do(func() {
		// html/template escapes interpolated values, so a name containing
		// markup is shown as text rather than rendered.
		templates, templatesErr = template.ParseFS(templatesFS, "templates/*.html")
	})
	return templates, templatesErr
}

// Render builds the subject and both bodies for a template. data carries
// FirstName, Link and AppURL.
func Render(name string, data any) (subject, html, text string, err error) {
	subject, ok := subjects[name]
	if !ok {
		return "", "", "", fmt.Errorf("unknown mail template %q", name)
	}

	tpl, err := load()
	if err != nil {
		return "", "", "", fmt.Errorf("parse mail templates: %w", err)
	}

	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name+".html", data); err != nil {
		return "", "", "", fmt.Errorf("render %s: %w", name, err)
	}
	html = buf.String()
	return subject, html, textFromHTML(html), nil
}

var (
	blockTagRE = regexp.MustCompile(`(?i)</(p|div|h[1-6]|tr|li)>|<br\s*/?>`)
	tagRE      = regexp.MustCompile(`(?s)<[^>]*>`)
	blankRE    = regexp.MustCompile(`\n{3,}`)
)

// textFromHTML derives the plain-text alternative. Keeping one source
// template means the two parts cannot drift apart.
func textFromHTML(html string) string {
	s := regexp.MustCompile(`(?is)<(style|title|head)[^>]*>.*?</(style|title|head)>`).ReplaceAllString(html, "")
	s = blockTagRE.ReplaceAllString(s, "\n")
	s = tagRE.ReplaceAllString(s, "")
	s = strings.NewReplacer(
		"&amp;", "&", "&lt;", "<", "&gt;", ">", "&#34;", `"`, "&quot;", `"`, "&#39;", "'", "&nbsp;", " ",
	).Replace(s)

	var lines []string
	for _, line := range strings.Split(s, "\n") {
		lines = append(lines, strings.TrimSpace(line))
	}
	return strings.TrimSpace(blankRE.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
