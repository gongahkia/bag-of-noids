package basket

import (
	"context"
	"sync"
)

// Letter is one sealed message waiting for a bag.
type Letter struct {
	ID       string
	Envelope []byte
}

// Mailbox carries sealed messages between computers that are not always awake
// at the same time. It is never trusted: it can lose, repeat, delay or reorder
// letters, but not read, change or forge them.
//
// A network mailbox must also make the reader prove it owns an address.
type Mailbox interface {
	Send(ctx context.Context, address string, envelope []byte) error
	Waiting(ctx context.Context, address string) ([]Letter, error)
	Remove(ctx context.Context, address, id string) error
}

// Memory is a mailbox inside one process, for tests and local trials.
type Memory struct {
	mu      sync.Mutex
	letters map[string][]Letter
}

func (m *Memory) Send(_ context.Context, address string, envelope []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.letters == nil {
		m.letters = map[string][]Letter{}
	}
	m.letters[address] = append(m.letters[address], Letter{ID: newID(), Envelope: append([]byte(nil), envelope...)})
	return nil
}

func (m *Memory) Waiting(_ context.Context, address string) ([]Letter, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Letter(nil), m.letters[address]...), nil
}

func (m *Memory) Remove(_ context.Context, address, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.letters[address][:0:0]
	for _, letter := range m.letters[address] {
		if letter.ID != id {
			kept = append(kept, letter)
		}
	}
	m.letters[address] = kept
	return nil
}
