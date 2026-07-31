package auth

import (
	"time"

	"bbs/internal/model"
)

type RegisterParams struct {
	Username    string
	Email       string
	Password    string
	CaptchaID   string
	CaptchaCode string
}

type LoginParams struct {
	UsernameOrEmail string
	Password        string
	CaptchaID       string
	CaptchaCode     string
	UserAgent       string
	IP              string
}

type UserDTO struct {
	ID              int64      `json:"id"`
	Username        string     `json:"username"`
	Email           string     `json:"email"`
	Role            string     `json:"role"`
	Status          string     `json:"status"`
	AvatarURL       string     `json:"avatar_url"`
	Bio             string     `json:"bio"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

func ToUserDTO(u *model.User) UserDTO {
	return UserDTO{
		ID:              u.ID,
		Username:        u.Username,
		Email:           u.Email,
		Role:            u.Role,
		Status:          u.Status,
		AvatarURL:       u.AvatarURL,
		Bio:             u.Bio,
		EmailVerifiedAt: u.EmailVerifiedAt,
		CreatedAt:       u.CreatedAt,
	}
}
