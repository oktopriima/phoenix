package dto

import (
	"time"

	"gitlab.com/parknparcel/phoenix/src/app/entity/models"
)

// UserResponse is what the API shows of a user. Build it from the model instead of
// returning the model, so columns like the password hash never reach the client.
type UserResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func NewUserResponse(u *models.User) UserResponse {
	return UserResponse{ID: u.ID, Name: u.Name, Email: u.Email, CreatedAt: u.CreatedAt}
}
