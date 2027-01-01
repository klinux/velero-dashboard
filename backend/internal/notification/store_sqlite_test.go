package notification

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

const testKey = "0123456789abcdef0123456789abcdef"

func rawURL(t *testing.T, path, id string) string {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var u string
	if err := db.QueryRow(`SELECT url FROM webhooks WHERE id = ?`, id).Scan(&u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestSQLiteStoreEncryptsWebhookURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	s, err := NewSQLiteStore(path, testKey, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	secret := "https://hooks.slack.com/services/T000/B000/secret-token"
	wh, err := s.Create(ctx, CreateWebhookRequest{Name: "n", Type: "slack", URL: secret, Events: []EventType{"backup_failed"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	stored := rawURL(t, path, wh.ID)
	if strings.Contains(stored, "secret-token") || !strings.HasPrefix(stored, encryptedURLPrefix) {
		t.Fatalf("URL stored in plaintext: %q", stored)
	}
	got, err := s.Get(ctx, wh.ID)
	if err != nil || got.URL != secret {
		t.Fatalf("Get = %v, %v; want %q", got, err, secret)
	}

	newURL := "https://example.com/hook/other-secret"
	if err := s.Update(ctx, wh.ID, UpdateWebhookRequest{URL: &newURL}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rawURL(t, path, wh.ID), "other-secret") {
		t.Fatal("updated URL stored in plaintext")
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || list[0].URL != newURL {
		t.Fatalf("List = %v, %v", list, err)
	}
	_ = s.Close()

	// Reopening with a different key must not silently return garbage.
	other, err := NewSQLiteStore(path, "ffffffffffffffffffffffffffffffff", zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	if _, err := other.Get(ctx, wh.ID); err == nil {
		t.Fatal("expected decrypt error with the wrong key")
	}
}

func TestSQLiteStoreEncryptsLegacyPlaintextRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	ctx := context.Background()
	plain, err := NewSQLiteStore(path, "", zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	legacy := "https://example.com/hook/legacy-secret"
	wh, err := plain.Create(ctx, CreateWebhookRequest{Name: "n", Type: "webhook", URL: legacy, Events: []EventType{"backup_failed"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if rawURL(t, path, wh.ID) != legacy {
		t.Fatal("without a key the URL should be stored as-is")
	}
	_ = plain.Close()

	s, err := NewSQLiteStore(path, testKey, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if strings.Contains(rawURL(t, path, wh.ID), "legacy-secret") {
		t.Fatal("legacy row was not encrypted on startup")
	}
	got, err := s.Get(ctx, wh.ID)
	if err != nil || got.URL != legacy {
		t.Fatalf("Get = %v, %v; want %q", got, err, legacy)
	}
}

func TestSQLiteStoreRejectsShortKey(t *testing.T) {
	if _, err := NewSQLiteStore(filepath.Join(t.TempDir(), "w.db"), "short", zap.NewNop()); err == nil {
		t.Fatal("expected error for a short key")
	}
}
