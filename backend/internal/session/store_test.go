package session

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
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

// Two stores on the same file (two processes, or the cluster and session
// stores) whose read-modify-write transactions overlap. With deferred
// transactions the second writer failed with SQLITE_BUSY_SNAPSHOT (517);
// with immediate transactions it waits for the first and both writes land.
func TestSQLiteOverlappingWritersBothSucceed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	a, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	b, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	ctx := context.Background()
	inA := make(chan struct{})
	resume := make(chan struct{})
	errA := make(chan error, 1)
	go func() {
		errA <- a.Update(ctx, func(s *State) {
			close(inA)
			<-resume // hold the transaction open while b tries to write
			s.Sessions["A"] = time.Now().Add(time.Hour)
		})
	}()
	<-inA
	errB := make(chan error, 1)
	go func() { errB <- b.Update(ctx, func(s *State) { s.Sessions["B"] = time.Now().Add(time.Hour) }) }()
	time.Sleep(100 * time.Millisecond) // b is now waiting on the lock
	close(resume)

	if err := <-errA; err != nil {
		t.Fatalf("writer A: %v", err)
	}
	if err := <-errB; err != nil {
		t.Fatalf("writer B: %v", err)
	}
	st, _ := a.Load(ctx)
	if _, ok := st.Sessions["A"]; !ok {
		t.Error("write A lost")
	}
	if _, ok := st.Sessions["B"]; !ok {
		t.Error("write B lost")
	}
}

func TestSQLiteManyConcurrentWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	stores := make([]*SQLiteStore, 3)
	for i := range stores {
		s, err := NewSQLiteStore(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		stores[i] = s
	}
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("s%d", i)
			errs <- stores[i%len(stores)].Update(ctx, func(s *State) { s.Sessions[id] = time.Now().Add(time.Hour) })
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent write failed: %v", err)
		}
	}
	st, _ := stores[0].Load(ctx)
	if len(st.Sessions) != 30 {
		t.Fatalf("got %d revocations, want 30 (writes lost)", len(st.Sessions))
	}
}

func TestMergeNeverUnrevokes(t *testing.T) {
	now := time.Now()
	local := State{}.Clone()
	local.Sessions["x"] = now.Add(time.Hour)
	local.Users["sub:a"] = now
	stale := State{}.Clone() // an older read of the store
	stale.Users["sub:a"] = now.Add(-time.Hour)
	stale.Sessions["y"] = now.Add(time.Hour)

	stale.Merge(local)
	if _, ok := stale.Sessions["x"]; !ok {
		t.Error("merge dropped a session revocation")
	}
	if !stale.Users["sub:a"].Equal(now) {
		t.Error("merge must keep the later user cutoff")
	}
	if _, ok := stale.Sessions["y"]; !ok {
		t.Error("merge dropped an entry from the other side")
	}
}
