package auth

import (
	"testing"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

func hashAt(t *testing.T, cost int) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte("pw"), cost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

// bcrypt's time is set by its cost, so the hash checked for unknown
// usernames must have the same cost as the real users' hashes, or response
// times reveal which usernames exist.
func TestDummyHashMatchesTheUsersCost(t *testing.T) {
	cases := []struct {
		name  string
		users map[string]localUser
		want  int
	}{
		{"users at cost 6", map[string]localUser{
			"a": {PasswordHash: hashAt(t, 6)}, "b": {PasswordHash: hashAt(t, 6)},
		}, 6},
		{"mixed costs use the highest", map[string]localUser{
			"a": {PasswordHash: hashAt(t, bcrypt.MinCost)}, "b": {PasswordHash: hashAt(t, 7)},
		}, 7},
		{"invalid hashes are ignored", map[string]localUser{
			"a": {PasswordHash: "not-a-hash"}, "b": {PasswordHash: hashAt(t, 5)},
		}, 5},
		{"no users: bcrypt default", map[string]localUser{}, bcrypt.DefaultCost},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, err := dummyHashFor(tc.users, zap.NewNop())
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := bcrypt.Cost(h); got != tc.want {
				t.Errorf("dummy hash cost = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestUnknownUserIsComparedAtTheUsersCost(t *testing.T) {
	p, err := NewBasicProvider("alice:"+hashAt(t, 6)+":admin", nil, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := bcrypt.Cost(p.dummyHash); got != 6 {
		t.Errorf("provider dummy cost = %d, want 6", got)
	}
	if u, status, _ := p.checkCredentials("nobody", "pw"); u != nil || status != 401 {
		t.Errorf("unknown user: got %v %d, want nil 401", u, status)
	}
}
