package session

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes/fake"
)

func exercise(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	st, err := s.Load(ctx)
	if err != nil || len(st.Sessions) != 0 {
		t.Fatalf("empty Load = %+v, %v", st, err)
	}
	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	cut := time.Now().UTC().Truncate(time.Second)
	if err := s.Update(ctx, func(st *State) {
		st.Sessions["a"] = exp
		st.Users["bob"] = cut
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ctx, func(st *State) { st.All = cut }); err != nil {
		t.Fatal(err)
	}
	st, err = s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Sessions["a"].Equal(exp) || !st.Users["bob"].Equal(cut) || !st.All.Equal(cut) {
		t.Fatalf("round trip lost data: %+v", st)
	}
}

func TestSQLiteStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	s, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	exercise(t, s)
	_ = s.Close()

	// Persists across restarts.
	s2, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s2.Close() }()
	st, _ := s2.Load(context.Background())
	if _, ok := st.Sessions["a"]; !ok {
		t.Fatal("revocation not persisted")
	}
}

func TestK8sStore(t *testing.T) {
	exercise(t, newK8sStore(fake.NewClientset(), "velero", zap.NewNop()))
}

func TestMemoryStore(t *testing.T) {
	exercise(t, NewMemoryStore())
}

func TestPrune(t *testing.T) {
	st := State{Sessions: map[string]time.Time{
		"old": time.Now().Add(-time.Minute),
		"new": time.Now().Add(time.Minute),
	}}
	st.Prune(time.Now())
	if _, ok := st.Sessions["old"]; ok {
		t.Error("expired entry kept")
	}
	if _, ok := st.Sessions["new"]; !ok {
		t.Error("live entry dropped")
	}
}
