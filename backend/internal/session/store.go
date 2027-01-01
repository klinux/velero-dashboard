// Package session persists the session revocation list: which sessions were
// logged out, and which users (or everyone) were signed out before a point
// in time. Session tokens are stateless JWTs; this list is what makes logout
// and "sign out everywhere" take effect before a token expires.
package session

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"k8s.io/client-go/rest"
)

// State is the revocation list. It stays small: revoked session IDs are
// pruned once their token has expired.
type State struct {
	// Sessions maps a revoked session ID (JWT jti) to its token expiry.
	Sessions map[string]time.Time `json:"sessions,omitempty"`
	// Users maps a username to a time; that user's sessions issued before it
	// are revoked.
	Users map[string]time.Time `json:"users,omitempty"`
	// All revokes every session issued before it.
	All time.Time `json:"all,omitempty"`
}

// Prune drops revoked session IDs whose tokens have expired anyway.
func (s *State) Prune(now time.Time) {
	for id, exp := range s.Sessions {
		if !exp.After(now) {
			delete(s.Sessions, id)
		}
	}
}

func (s *State) ensureMaps() {
	if s.Sessions == nil {
		s.Sessions = map[string]time.Time{}
	}
	if s.Users == nil {
		s.Users = map[string]time.Time{}
	}
}

// Store persists the revocation State.
type Store interface {
	Load(ctx context.Context) (State, error)
	// Update applies mutate to the current state and saves it atomically.
	Update(ctx context.Context, mutate func(*State)) error
	Close() error
}

// StoreConfig selects the backend, mirroring the cluster and webhook stores.
type StoreConfig struct {
	StorageType string // "auto", "kubernetes", "sqlite"
	DBPath      string // SQLite
	Namespace   string // Kubernetes
}

// NewStore creates the revocation store for the configured storage type.
func NewStore(cfg StoreConfig, logger *zap.Logger) (Store, error) {
	storageType := cfg.StorageType
	if storageType == "" || storageType == "auto" {
		if _, err := rest.InClusterConfig(); err == nil {
			storageType = "kubernetes"
		} else {
			storageType = "sqlite"
		}
	}
	switch storageType {
	case "kubernetes":
		return NewK8sStore(cfg.Namespace, logger)
	case "sqlite":
		dbPath := cfg.DBPath
		if dbPath == "" {
			dbPath = "./clusters.db"
		}
		return NewSQLiteStore(dbPath)
	default:
		return nil, fmt.Errorf("unknown session storage type: %s", storageType)
	}
}
