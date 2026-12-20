package handler

import "testing"

func TestProtectedAccounts(t *testing.T) {
	for _, c := range []struct {
		actor, target string
		want          bool
	}{
		{"admin", "superadmin", false}, {"admin", "admin", false}, {"user", "user", false}, {"superadmin", "root", false}, {"root", "admin", true}, {"admin", "user", true},
	} {
		if canManageRole(c.actor, c.target) != c.want {
			t.Errorf("%s managing %s", c.actor, c.target)
		}
	}
}
