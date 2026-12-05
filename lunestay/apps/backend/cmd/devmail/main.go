// Command devmail is a throwaway inbox for local development and end-to-end
// tests on machines without Docker, where Mailpit is not available.
//
// It accepts SMTP on :1025, keeps messages in memory, and serves the three
// Mailpit API endpoints the e2e test uses, so the same test works against
// either this or a real Mailpit.
//
//	go run ./cmd/devmail -smtp 127.0.0.1:1025 -http 127.0.0.1:8025
//
// It is never used in production: mail there goes through a real relay.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// message is one captured email, in Mailpit's wire shape.
type message struct {
	ID      string    `json:"ID"`
	From    address   `json:"From"`
	To      []address `json:"To"`
	Subject string    `json:"Subject"`
	Created time.Time `json:"Created"`
	HTML    string    `json:"HTML"`
	Text    string    `json:"Text"`
}

type address struct {
	Name    string `json:"Name"`
	Address string `json:"Address"`
}

// inbox holds everything received, newest first.
type inbox struct {
	mu       sync.RWMutex
	messages []message
	nextID   int
}

func (b *inbox) add(m message) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nextID++
	m.ID = strconv.Itoa(b.nextID)
	m.Created = time.Now()
	b.messages = append([]message{m}, b.messages...)
	log.Printf("devmail: %q -> %s", m.Subject, recipients(m))
}

func (b *inbox) all() []message {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]message, len(b.messages))
	copy(out, b.messages)
	return out
}

func (b *inbox) find(id string) (message, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, m := range b.messages {
		if m.ID == id {
			return m, true
		}
	}
	return message{}, false
}

func (b *inbox) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.messages = nil
}

func recipients(m message) string {
	var out []string
	for _, a := range m.To {
		out = append(out, a.Address)
	}
	return strings.Join(out, ", ")
}

func main() {
	smtpAddr := flag.String("smtp", "127.0.0.1:1025", "SMTP listen address")
	httpAddr := flag.String("http", "127.0.0.1:8025", "HTTP API listen address")
	flag.Parse()

	box := &inbox{}

	smtpLn, err := net.Listen("tcp", *smtpAddr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "devmail:", err)
		os.Exit(1)
	}
	go serveSMTP(smtpLn, box)
	log.Printf("devmail: SMTP on %s, API on %s", *smtpAddr, *httpAddr)

	if err := http.ListenAndServe(*httpAddr, apiRoutes(box)); err != nil {
		fmt.Fprintln(os.Stderr, "devmail:", err)
		os.Exit(1)
	}
}

// apiRoutes serves the subset of Mailpit's API the tests use.
func apiRoutes(box *inbox) http.Handler {
	mux := http.NewServeMux()

	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	mux.HandleFunc("/api/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			box.reset()
			w.WriteHeader(http.StatusOK)
			return
		}
		all := box.all()
		writeJSON(w, map[string]any{"messages": all, "total": len(all)})
	})

	mux.HandleFunc("/api/v1/search", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		want := strings.ToLower(strings.TrimPrefix(query, "to:"))

		var found []message
		for _, m := range box.all() {
			for _, a := range m.To {
				if strings.EqualFold(a.Address, want) {
					found = append(found, m)
					break
				}
			}
		}
		writeJSON(w, map[string]any{"messages": found, "total": len(found)})
	})

	mux.HandleFunc("/api/v1/message/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/message/")
		m, ok := box.find(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, m)
	})

	return mux
}

func serveSMTP(ln net.Listener, box *inbox) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleSMTP(conn, box)
	}
}

// handleSMTP speaks just enough SMTP for net/smtp to deliver a message.
func handleSMTP(conn net.Conn, box *inbox) {
	defer conn.Close()

	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	reply := func(format string, args ...any) {
		fmt.Fprintf(w, format+"\r\n", args...)
		_ = w.Flush()
	}

	reply("220 devmail ESMTP")

	var to []address
	var from address
	var body strings.Builder
	inData := false

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")

		if inData {
			if trimmed == "." {
				inData = false
				box.add(parseMessage(body.String(), from, to))
				body.Reset()
				to = nil
				reply("250 2.0.0 Ok: queued")
				continue
			}
			// Undo the dot-stuffing the sender applied.
			body.WriteString(strings.TrimPrefix(trimmed, ".") + "\n")
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "EHLO"):
			reply("250-devmail greets you")
			reply("250 8BITMIME")
		case strings.HasPrefix(trimmed, "HELO"):
			reply("250 devmail")
		case strings.HasPrefix(trimmed, "MAIL FROM"):
			from = address{Address: bracketed(trimmed)}
			reply("250 2.0.0 Ok")
		case strings.HasPrefix(trimmed, "RCPT TO"):
			to = append(to, address{Address: bracketed(trimmed)})
			reply("250 2.0.0 Ok")
		case trimmed == "DATA":
			inData = true
			reply("354 End data with <CR><LF>.<CR><LF>")
		case trimmed == "RSET":
			to = nil
			body.Reset()
			reply("250 2.0.0 Ok")
		case trimmed == "QUIT":
			reply("221 2.0.0 Bye")
			return
		default:
			reply("250 2.0.0 Ok")
		}
	}
}

// bracketed pulls someone@example.com out of "MAIL FROM:<someone@example.com>".
func bracketed(line string) string {
	start := strings.Index(line, "<")
	end := strings.LastIndex(line, ">")
	if start < 0 || end <= start {
		if idx := strings.Index(line, ":"); idx >= 0 {
			return strings.TrimSpace(line[idx+1:])
		}
		return ""
	}
	return line[start+1 : end]
}

// parseMessage splits the raw message into its headers and its two bodies.
func parseMessage(raw string, from address, to []address) message {
	m := message{From: from, To: to}

	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err == nil {
		m.Subject = parsed.Header.Get("Subject")
	}

	// A crude multipart split is enough here: the sender is our own mailer,
	// which always produces text first and HTML second.
	lower := strings.ToLower(raw)
	htmlStart := strings.Index(lower, "content-type: text/html")
	textStart := strings.Index(lower, "content-type: text/plain")

	if htmlStart >= 0 {
		m.HTML = afterBlankLine(raw[htmlStart:])
	}
	if textStart >= 0 {
		section := raw[textStart:]
		if htmlStart > textStart {
			section = raw[textStart:htmlStart]
		}
		m.Text = afterBlankLine(section)
	}
	if m.HTML == "" && m.Text == "" {
		m.Text = afterBlankLine(raw)
	}
	return m
}

// afterBlankLine returns everything past the first empty line, trimming the
// MIME boundary that follows the part.
func afterBlankLine(section string) string {
	idx := strings.Index(section, "\n\n")
	if idx < 0 {
		return ""
	}
	body := section[idx+2:]
	if cut := strings.Index(body, "\n--lunestay-"); cut >= 0 {
		body = body[:cut]
	}
	return strings.TrimSpace(body)
}
