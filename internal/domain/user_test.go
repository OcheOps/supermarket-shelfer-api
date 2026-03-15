package domain

import "testing"

func TestRole_IsValid(t *testing.T) {
	tests := []struct {
		role  Role
		valid bool
	}{
		{RoleSuperAdmin, true},
		{RoleOwner, true},
		{RoleBranchManager, true},
		{RoleCashier, true},
		{Role("admin"), false},
		{Role(""), false},
		{Role("OWNER"), false},
	}

	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			if got := tt.role.IsValid(); got != tt.valid {
				t.Errorf("Role(%q).IsValid() = %v, want %v", tt.role, got, tt.valid)
			}
		})
	}
}
