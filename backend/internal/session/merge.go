package session

// Merge adds every revocation in other to s. The revocation list only ever
// grows (entries leave it only once their tokens have expired), so merging
// two copies never un-revokes anything, whatever order they were read in.
func (s *State) Merge(other State) {
	s.ensureMaps()
	for id, exp := range other.Sessions {
		if exp.After(s.Sessions[id]) {
			s.Sessions[id] = exp
		}
	}
	for user, cutoff := range other.Users {
		if cutoff.After(s.Users[user]) {
			s.Users[user] = cutoff
		}
	}
	if other.All.After(s.All) {
		s.All = other.All
	}
}

// Empty reports whether the state holds no revocations.
func (s State) Empty() bool {
	return len(s.Sessions) == 0 && len(s.Users) == 0 && s.All.IsZero()
}

// Clone returns a deep copy of s.
func (s State) Clone() State {
	return clone(s)
}
