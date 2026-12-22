package main

import (
	"testing"

	"control/internal/db"
)

func TestRDPGuestCredentials(t *testing.T) {
	for _, tc := range []struct{ session, want string }{
		{"", "ubuntu"},
		{"root", "ubuntu"},
		{"0", "ubuntu"},
		{"ubuntu", "ubuntu"},
		{"dummie", "dummie"},
		{"dummie:users", "dummie"},
	} {
		user, pass := rdpGuestCredentials(tc.session)
		if user != tc.want || pass != tc.want {
			t.Errorf("rdpGuestCredentials(%q) = %q/%q, want %q", tc.session, user, pass, tc.want)
		}
	}
}

func TestVMSessionUser(t *testing.T) {
	spec := []byte(`{"image":{"user":"dummie"}}`)
	if got := vmSessionUser(db.Vm{Spec: spec}); got != "dummie" {
		t.Errorf("image user: got %q", got)
	}
	if got := vmSessionUser(db.Vm{Spec: spec, DefaultUser: "alice"}); got != "alice" {
		t.Errorf("default_user should win: got %q", got)
	}
	if got := vmSessionUser(db.Vm{Spec: []byte(`{}`)}); got != "" {
		t.Errorf("no user: got %q", got)
	}
}
