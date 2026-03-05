// Package store provides an in-memory, thread-safe circular buffer that retains
// the last N messages received by Service B.
package store

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

const maxMessages = 5

// Message is a single received message with metadata assigned by Service B.
type Message struct {
	ID         string          `json:"id"`
	ReceivedAt time.Time       `json:"received_at"`
	Payload    json.RawMessage `json:"payload"`
}

// Store is a thread-safe circular buffer of the last maxMessages messages.
type Store struct {
	mu       sync.RWMutex
	messages [maxMessages]*Message
	next     int // index where the next write goes
	count    int // how many slots are filled (capped at maxMessages)
}

// New returns an empty Store.
func New() *Store {
	return &Store{}
}

// Add appends a new message to the store, evicting the oldest if full.
// It returns the stored *Message (with assigned ID and timestamp).
func (s *Store) Add(payload []byte) *Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	msg := &Message{
		ID:         newID(),
		ReceivedAt: time.Now().UTC(),
		Payload:    json.RawMessage(payload),
	}

	s.messages[s.next] = msg
	s.next = (s.next + 1) % maxMessages
	if s.count < maxMessages {
		s.count++
	}

	return msg
}

// Last returns the stored messages ordered from oldest to newest.
func (s *Store) Last() []*Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*Message, 0, s.count)
	if s.count < maxMessages {
		// Buffer not yet full: messages live at indices 0..count-1 in order.
		for i := 0; i < s.count; i++ {
			result = append(result, s.messages[i])
		}
	} else {
		// Buffer full: s.next points at the oldest entry.
		for i := 0; i < maxMessages; i++ {
			result = append(result, s.messages[(s.next+i)%maxMessages])
		}
	}

	return result
}

// newID generates a short random hex identifier.
func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
