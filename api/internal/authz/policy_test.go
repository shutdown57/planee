package authz

import "testing"

func TestRoleBoundaries(t *testing.T) {
	enforcer, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role, scope, action string
		allowed             bool
	}{
		{"owner", "workspace", "transfer", true},
		{"owner", "workspace", "invite", true},
		{"owner", "project", "read", false},
		{"admin", "workspace", "roles", false},
		{"admin", "workspace", "create-project", true},
		{"admin", "project", "read", false},
		{"member", "workspace", "invite", false},
		{"admin", "workspace", "delete", false},
		{"owner", "workspace", "delete", true},
		{"platform_admin", "workspace", "delete", true},
		{"member", "workspace", "chat", true},
		{"manager", "project", "work", true},
		{"manager", "project", "manage", true},
		{"manager", "workspace", "invite", false},
		{"contributor", "project", "manage", false},
		{"contributor", "project", "work", true},
		{"unknown", "project", "read", false},
	} {
		t.Run(tc.role+"/"+tc.scope+"/"+tc.action, func(t *testing.T) {
			actual, err := enforcer.Enforce(tc.role, tc.scope, tc.action)
			if err != nil || actual != tc.allowed {
				t.Fatalf("allowed=%t, err=%v, want %t", actual, err, tc.allowed)
			}
		})
	}
}
