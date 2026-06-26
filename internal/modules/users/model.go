package users

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserRole string

const (
	UserRoleOwner      UserRole = "owner"
	UserRoleManager    UserRole = "manager"
	UserRoleMechanic   UserRole = "mechanic"
	UserRoleAccountant UserRole = "accountant"
)

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusInvited  UserStatus = "invited"
	UserStatusDisabled UserStatus = "disabled"
)

type User struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	TenantID  *uuid.UUID     `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	Email     string         `gorm:"type:varchar(320);not null;uniqueIndex:idx_users_email" json:"email"`
	FullName  string         `gorm:"type:varchar(160);not null" json:"full_name"`
	Role      UserRole       `gorm:"type:varchar(32);not null;default:'owner'" json:"role"`
	Status    UserStatus     `gorm:"type:varchar(32);not null;default:'active'" json:"status"`
	CreatedAt time.Time      `gorm:"not null" json:"created_at"`
	UpdatedAt time.Time      `gorm:"not null" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (User) TableName() string {
	return "users"
}

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	if u.Role == "" {
		u.Role = UserRoleOwner
	}
	if u.Status == "" {
		u.Status = UserStatusActive
	}
	return nil
}
