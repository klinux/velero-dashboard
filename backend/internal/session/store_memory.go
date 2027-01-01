package session

import (
	"context"
	"sync"
)

// MemoryStore keeps the revocation list in memory (tests, single process).
type MemoryStore struct {
	mu    sync.Mutex
	state State
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

func (m *MemoryStore) Load(_ context.Context) (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return clone(m.state), nil
}

func (m *MemoryStore) Update(_ context.Context, mutate func(*State)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := clone(m.state)
	st.ensureMaps()
	mutate(&st)
	m.state = st
	return nil
}

func (m *MemoryStore) Close() error { return nil }

func clone(s State) State {
	out := State{All: s.All}
	out.ensureMaps()
	for k, v := range s.Sessions {
		out.Sessions[k] = v
	}
	for k, v := range s.Users {
		out.Users[k] = v
	}
	return out
}
