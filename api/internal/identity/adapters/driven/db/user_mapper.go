package db

import (
	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
)

// ToUserEntity converts Ent User model to domain entity.
func ToUserEntity(m *generate.User) *entity.User {
	if m == nil {
		return nil
	}
	u := &entity.User{
		ID:              m.ID,
		Username:        m.Username,
		SecurityStatus:  userSecurityStatus(m.StatusID),
		SecurityVersion: uint64(m.SecurityVersion),
		ProfilePublic:   m.ProfilePublic,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
	return u
}

func userSecurityStatus(id int) entity.UserSecurityStatus {
	switch id {
	case identityconstant.UserStatusInvitedID:
		return entity.UserSecurityStatusInvited
	case identityconstant.UserStatusActiveID:
		return entity.UserSecurityStatusActive
	case identityconstant.UserStatusSuspendedID:
		return entity.UserSecurityStatusSuspended
	case identityconstant.UserStatusDeletedID:
		return entity.UserSecurityStatusDeleted
	default:
		return ""
	}
}

func userSecurityStatusID(status entity.UserSecurityStatus) int {
	switch status {
	case entity.UserSecurityStatusInvited:
		return identityconstant.UserStatusInvitedID
	case entity.UserSecurityStatusActive:
		return identityconstant.UserStatusActiveID
	case entity.UserSecurityStatusSuspended:
		return identityconstant.UserStatusSuspendedID
	case entity.UserSecurityStatusDeleted:
		return identityconstant.UserStatusDeletedID
	default:
		return 0
	}
}

// ToUserModel converts domain entity to Ent User model.
func ToUserModel(e *entity.User) *generate.User {
	if e == nil {
		return nil
	}
	m := &generate.User{
		ID:              e.ID,
		Username:        e.Username,
		StatusID:        userSecurityStatusID(e.SecurityStatus),
		SecurityVersion: int64(e.SecurityVersion),
		ProfilePublic:   e.ProfilePublic,
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
	}
	return m
}
