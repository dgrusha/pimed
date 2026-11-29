package httpapi

import (
	"encoding/json"
	"time"

	"pimed/internal/domain/feature"
	"pimed/internal/domain/user"
)

type userDTO struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	Disabled  bool      `json:"disabled"`
}

func toUserDTO(u user.User) userDTO {
	return userDTO{ID: u.ID, Username: u.Username, Role: string(u.Role), CreatedAt: u.CreatedAt.UTC(), Disabled: u.Disabled}
}

type userResponse struct {
	User userDTO `json:"user"`
}

type usersResponse struct {
	Users []userDTO `json:"users"`
}

type featureDTO struct {
	Key       string `json:"key"`
	Available bool   `json:"available"`
	Enabled   bool   `json:"enabled"`
}

func toFeatureDTO(f feature.Feature) featureDTO {
	return featureDTO{Key: string(f.Key), Available: f.Available, Enabled: f.Enabled}
}

type featureResponse struct {
	Feature featureDTO `json:"feature"`
}

type featuresResponse struct {
	Features []featureDTO `json:"features"`
}

type setupStatusResponse struct {
	NeedsSetup bool `json:"needsSetup"`
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type setupRequest struct {
	SetupCode string `json:"setupCode"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type passwordRequest struct {
	Password string `json:"password"`
}

type updateUserRequest struct {
	Disabled json.RawMessage `json:"disabled"` // must be exactly true or false
}

type createUserRequest struct {
	Username string  `json:"username"`
	Password string  `json:"password"`
	Role     *string `json:"role"` // nil when omitted (defaults to "user")
}

type setFeatureRequest struct {
	Enabled json.RawMessage `json:"enabled"` // must be exactly true or false
}
