package mail

import (
	"context"
	"strings"
	"sync"
)

// Memory records messages instead of sending them. Tests assert on what the
// user would have received, which is the behaviour that matters.
type Memory struct {
	mu       sync.Mutex
	messages []Message
}

var _ Mailer = (*Memory)(nil)

// Send records the message.
func (m *Memory) Send(_ context.Context, msg Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}

// Sent returns a copy of everything sent so far.
func (m *Memory) Sent() []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Message, len(m.messages))
	copy(out, m.messages)
	return out
}

// Last returns the most recent message addressed to to.
func (m *Memory) Last(to string) (Message, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.messages) - 1; i >= 0; i-- {
		if strings.EqualFold(m.messages[i].To, to) {
			return m.messages[i], true
		}
	}
	return Message{}, false
}

// Reset forgets every recorded message.
func (m *Memory) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = nil
}
