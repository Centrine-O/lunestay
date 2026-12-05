// Package users exposes the user-facing shapes of an account. Keeping them
// here, apart from the sqlc row type, is what stops password_hash and
// google_sub from ever reaching a client.
package users

import (
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
)

// MeResponse is the account as its owner sees it.
type MeResponse struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	Phone         *string   `json:"phone"`
	Bio           *string   `json:"bio"`
	AvatarURL     *string   `json:"avatar_url"`
	IsHost        bool      `json:"is_host"`
	EmailVerified bool      `json:"email_verified"`
	PhoneVerified bool      `json:"phone_verified"`
	Role          string    `json:"role"`
	CreatedAt     time.Time `json:"created_at"`
}

// Me builds the response for an account's owner.
func Me(u sqlc.User) MeResponse {
	return MeResponse{
		ID:            u.ID,
		Email:         u.Email,
		FirstName:     u.FirstName,
		LastName:      u.LastName,
		Phone:         u.Phone,
		Bio:           u.Bio,
		AvatarURL:     u.AvatarUrl,
		IsHost:        u.IsHost,
		EmailVerified: u.EmailVerifiedAt != nil,
		PhoneVerified: u.PhoneVerifiedAt != nil,
		Role:          u.Role,
		CreatedAt:     u.CreatedAt,
	}
}

// PublicProfile is what any visitor may see. It deliberately carries no
// email, phone or last name.
type PublicProfile struct {
	ID        int64     `json:"id"`
	FirstName string    `json:"first_name"`
	AvatarURL *string   `json:"avatar_url"`
	Bio       *string   `json:"bio"`
	IsHost    bool      `json:"is_host"`
	JoinedAt  time.Time `json:"joined_at"`
}

// Public builds the visitor-facing profile.
func Public(u sqlc.User) PublicProfile {
	return PublicProfile{
		ID:        u.ID,
		FirstName: u.FirstName,
		AvatarURL: u.AvatarUrl,
		Bio:       u.Bio,
		IsHost:    u.IsHost,
		JoinedAt:  u.CreatedAt,
	}
}
