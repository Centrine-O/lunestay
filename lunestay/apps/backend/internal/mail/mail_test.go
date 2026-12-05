package mail_test

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/mail"
)

func TestRenderVerify(t *testing.T) {
	subject, html, text, err := mail.Render("verify_email", map[string]any{
		"FirstName": "Ann",
		"Link":      "http://localhost:3000/verify-email?token=abc123",
		"AppURL":    "http://localhost:3000",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if subject == "" {
		t.Error("subject must not be empty")
	}
	for _, want := range []string{"Ann", "http://localhost:3000/verify-email?token=abc123"} {
		if !strings.Contains(html, want) {
			t.Errorf("html should contain %q; got:\n%s", want, html)
		}
	}
	if !strings.Contains(text, "http://localhost:3000/verify-email?token=abc123") {
		t.Errorf("the plain-text part should carry the link; got:\n%s", text)
	}
}

// A name is attacker-supplied: it must never become live markup.
func TestRenderEscapesHTML(t *testing.T) {
	_, html, _, err := mail.Render("verify_email", map[string]any{
		"FirstName": "<b>Ann</b>",
		"Link":      "http://localhost:3000/verify-email?token=abc",
		"AppURL":    "http://localhost:3000",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "<b>Ann</b>") {
		t.Errorf("the name must be escaped, not rendered as markup; got:\n%s", html)
	}
	if !strings.Contains(html, "&lt;b&gt;Ann&lt;/b&gt;") {
		t.Errorf("want the escaped name in the html; got:\n%s", html)
	}
}

func TestRenderEveryTemplate(t *testing.T) {
	data := map[string]any{
		"FirstName": "Ann",
		"Link":      "http://localhost:3000/reset-password?token=abc",
		"AppURL":    "http://localhost:3000",
	}
	for _, name := range []string{"verify_email", "reset_password", "password_changed", "signup_attempt"} {
		subject, html, text, err := mail.Render(name, data)
		if err != nil {
			t.Errorf("Render(%s): %v", name, err)
			continue
		}
		if subject == "" || html == "" || text == "" {
			t.Errorf("Render(%s) returned an empty part: subject=%q html=%d bytes text=%d bytes",
				name, subject, len(html), len(text))
		}
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, _, _, err := mail.Render("no_such_template", nil); err == nil {
		t.Fatal("expected an error for an unknown template name")
	}
}

func TestMemoryMailerRecordsMessages(t *testing.T) {
	ctx := context.Background()
	m := &mail.Memory{}

	msg := mail.Message{To: "ann@example.com", Subject: "Verify", HTML: "<p>hi</p>", Text: "hi"}
	if err := m.Send(ctx, msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if err := m.Send(ctx, mail.Message{To: "ben@example.com", Subject: "Other"}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if got := len(m.Sent()); got != 2 {
		t.Fatalf("Sent() has %d messages, want 2", got)
	}
	last, ok := m.Last("ann@example.com")
	if !ok {
		t.Fatal("Last did not find the message for ann@example.com")
	}
	if last.Subject != "Verify" {
		t.Errorf("subject = %q, want Verify", last.Subject)
	}
	if _, ok := m.Last("nobody@example.com"); ok {
		t.Error("Last should report false for an address with no mail")
	}
}

// TestSMTPSend drives the real net/smtp client against an in-process SMTP
// server. Mailpit needs Docker, which this machine does not have; what
// matters here is that NewSMTP speaks the protocol and sends the right
// envelope and headers.
func TestSMTPSend(t *testing.T) {
	srv := startFakeSMTP(t)

	mailer := mail.NewSMTP(config.SMTPConfig{
		Host: srv.host,
		Port: srv.port,
	}, "Lunestay <no-reply@lunestay.local>")

	err := mailer.Send(context.Background(), mail.Message{
		To:      "ann@example.com",
		Subject: "Verify your email",
		HTML:    "<p>Hello Ann</p>",
		Text:    "Hello Ann",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	got := srv.wait(t)
	if !strings.Contains(got, "RCPT TO:<ann@example.com>") {
		t.Errorf("envelope recipient missing; transcript:\n%s", got)
	}
	if !strings.Contains(got, "MAIL FROM:<no-reply@lunestay.local>") {
		t.Errorf("envelope sender should be the bare address; transcript:\n%s", got)
	}
	if !strings.Contains(got, "Subject: Verify your email") {
		t.Errorf("subject header missing; transcript:\n%s", got)
	}
	if !strings.Contains(got, "multipart/alternative") {
		t.Errorf("want a multipart/alternative body; transcript:\n%s", got)
	}
	if !strings.Contains(got, "Hello Ann") {
		t.Errorf("body missing; transcript:\n%s", got)
	}
}

// fakeSMTP is a single-message SMTP server that records its session.
type fakeSMTP struct {
	host       string
	port       int
	done       chan struct{}
	mu         sync.Mutex
	transcript strings.Builder
}

func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	addr := ln.Addr().(*net.TCPAddr)
	s := &fakeSMTP{host: addr.IP.String(), port: addr.Port, done: make(chan struct{})}

	go func() {
		defer close(s.done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		s.serve(conn)
	}()
	return s
}

func (s *fakeSMTP) serve(conn net.Conn) {
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	reply := func(format string, args ...any) {
		fmt.Fprintf(w, format+"\r\n", args...)
		_ = w.Flush()
	}

	reply("220 fake ESMTP")
	inData := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		s.mu.Lock()
		s.transcript.WriteString(line)
		s.mu.Unlock()

		trimmed := strings.TrimRight(line, "\r\n")
		if inData {
			if trimmed == "." {
				inData = false
				reply("250 2.0.0 Ok: queued")
			}
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "EHLO"):
			reply("250-fake greets you")
			reply("250 8BITMIME")
		case strings.HasPrefix(trimmed, "HELO"):
			reply("250 fake")
		case strings.HasPrefix(trimmed, "MAIL FROM"), strings.HasPrefix(trimmed, "RCPT TO"):
			reply("250 2.0.0 Ok")
		case trimmed == "DATA":
			inData = true
			reply("354 End data with <CR><LF>.<CR><LF>")
		case trimmed == "QUIT":
			reply("221 2.0.0 Bye")
			return
		default:
			reply("250 2.0.0 Ok")
		}
	}
}

func (s *fakeSMTP) wait(t *testing.T) string {
	t.Helper()
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transcript.String()
}
