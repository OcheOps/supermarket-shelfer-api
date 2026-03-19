package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleSuperAdmin    Role = "super_admin"
	RoleOwner         Role = "owner"
	RoleBranchManager Role = "branch_manager"
	RoleCashier       Role = "cashier"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleSuperAdmin, RoleOwner, RoleBranchManager, RoleCashier:
		return true
	}
	return false
}

type User struct {
	ID           uuid.UUID  `json:"id"`
	TenantID     uuid.UUID  `json:"tenant_id"`
	BranchID     *uuid.UUID `json:"branch_id"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	Role         Role       `json:"role"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
