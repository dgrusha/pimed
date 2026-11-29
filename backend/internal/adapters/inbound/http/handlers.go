package httpapi

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"pimed/internal/app"
	"pimed/internal/domain/feature"
	"pimed/internal/domain/user"
)

func (a *api) setupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := a.svc.NeedsSetup(r.Context())
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, setupStatusResponse{NeedsSetup: needs})
}

func (a *api) setup(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}

	// Wrong setup codes count as failed logins of the client IP.
	ip := a.ips.clientIP(r)
	attempt, retry, ok := a.limiter.Acquire("ip:" + ip)
	if !ok {
		// A closed setup still answers 409 first (docs/api.md).
		if needs, err := a.svc.NeedsSetup(r.Context()); err == nil && !needs {
			a.respondError(w, r, user.ErrSetupCompleted)
			return
		}
		a.log.InfoContext(r.Context(), "setup rate limited", "ip", ip)
		tooManyAttempts(w, retry, "too many attempts, try again later")
		return
	}
	res, err := a.svc.Setup(r.Context(), req.SetupCode, req.Username, req.Password)
	if errors.Is(err, app.ErrInvalidSetupCode) {
		attempt.Fail()
		a.log.WarnContext(r.Context(), "setup with invalid setup code", "ip", ip)
	} else {
		attempt.Release()
	}
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "initial admin created", "user", res.User.Username)
	a.cookies.set(w, res.Token, res.ExpiresAt)
	writeJSON(w, http.StatusCreated, userResponse{User: toUserDTO(res.User)})
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}

	// Rate-limit per client IP and per username. Malformed usernames cannot
	// match an account, so they are only limited by IP.
	ip := a.ips.clientIP(r)
	keys := []string{"ip:" + ip}
	userKey := ""
	if name, err := user.NormalizeUsername(req.Username); err == nil {
		userKey = "u:" + name
		keys = append(keys, userKey)
	}
	attempt, retry, ok := a.limiter.Acquire(keys...)
	if !ok {
		a.log.InfoContext(r.Context(), "login rate limited", "ip", ip)
		tooManyAttempts(w, retry, "too many login attempts, try again later")
		return
	}

	res, err := a.svc.Login(r.Context(), req.Username, req.Password)
	switch {
	case err == nil:
		// Clear the username's failures only; the IP keeps its count so one
		// successful login cannot launder an attacker's failures.
		attempt.Succeed(userKey)
	case errors.Is(err, user.ErrInvalidCredentials):
		attempt.Fail()
		a.log.InfoContext(r.Context(), "login failed", "ip", ip)
	default:
		attempt.Release()
	}
	if err != nil {
		a.respondError(w, r, err)
		return
	}

	// Replace any session the client already had instead of leaving it alive.
	if old := sessionToken(r); old != "" {
		if err := a.svc.Logout(r.Context(), old); err != nil {
			a.log.WarnContext(r.Context(), "delete previous session failed", "err", err)
		}
	}
	a.cookies.set(w, res.Token, res.ExpiresAt)
	writeJSON(w, http.StatusOK, userResponse{User: toUserDTO(res.User)})
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.Logout(r.Context(), sessionToken(r)); err != nil {
		a.respondError(w, r, err)
		return
	}
	a.cookies.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	writeJSON(w, http.StatusOK, userResponse{User: toUserDTO(u)})
}

func (a *api) changePassword(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	var req changePasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}
	// Gated by a per-account key, so failed logins by strangers cannot block a
	// signed-in user. Wrong current passwords also count as failed logins of
	// the username, so a stolen session cannot be used to guess the password.
	key := "pw:" + strconv.FormatInt(actor.ID, 10)
	attempt, retry, ok := a.limiter.Acquire(key)
	if !ok {
		a.log.InfoContext(r.Context(), "password change rate limited", "user", actor.Username)
		tooManyAttempts(w, retry, "too many attempts, try again later")
		return
	}
	res, err := a.svc.ChangePassword(r.Context(), actor, req.CurrentPassword, req.NewPassword)
	switch {
	case err == nil:
		attempt.Succeed(key)
	case errors.Is(err, app.ErrWrongPassword):
		attempt.Fail()
		a.limiter.AddFailure("u:" + actor.Username)
		a.log.InfoContext(r.Context(), "password change with wrong current password", "user", actor.Username)
	default:
		attempt.Release()
	}
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "password changed", "user", actor.Username)
	a.cookies.set(w, res.Token, res.ExpiresAt) // all old sessions were revoked
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	res, err := a.svc.RevokeOtherSessions(r.Context(), actor)
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "other sessions revoked", "user", actor.Username)
	a.cookies.set(w, res.Token, res.ExpiresAt) // the current session was rotated
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	users, err := a.svc.ListUsers(r.Context(), actor)
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	resp := usersResponse{Users: make([]userDTO, 0, len(users))}
	for _, u := range users {
		resp.Users = append(resp.Users, toUserDTO(u))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) createUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	var req createUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}
	// Omitted role means the default; an explicit "" is invalid.
	role := ""
	if req.Role != nil {
		parsed, err := user.ParseRole(*req.Role)
		if err != nil {
			a.respondError(w, r, err)
			return
		}
		role = string(parsed)
	}
	u, err := a.svc.CreateUser(r.Context(), actor, app.CreateUserInput{
		Username: req.Username, Password: req.Password, Role: role,
	})
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "user created", "user", u.Username, "role", u.Role, "by", actor.Username)
	writeJSON(w, http.StatusCreated, userResponse{User: toUserDTO(u)})
}

func (a *api) listFeatures(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	features, err := a.svc.ListFeatures(r.Context(), actor)
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	resp := featuresResponse{Features: make([]featureDTO, 0, len(features))}
	for _, f := range features {
		resp.Features = append(resp.Features, toFeatureDTO(f))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) setFeature(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	var req setFeatureRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}
	enabled, ok := parseBool(req.Enabled)
	if !ok {
		writeError(w, http.StatusBadRequest, `"enabled" must be true or false`)
		return
	}
	f, err := a.svc.SetFeatureEnabled(r.Context(), actor, feature.Key(r.PathValue("key")), enabled)
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "feature toggled", "feature", f.Key, "enabled", f.Enabled, "by", actor.Username)
	writeJSON(w, http.StatusOK, featureResponse{Feature: toFeatureDTO(f)})
}

func (a *api) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	var req updateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}
	disabled, ok := parseBool(req.Disabled)
	if !ok {
		writeError(w, http.StatusBadRequest, `"disabled" must be true or false`)
		return
	}
	id, ok := userID(w, r)
	if !ok {
		return
	}
	u, err := a.svc.SetUserDisabled(r.Context(), actor, id, disabled)
	if err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "user updated", "user", u.Username, "disabled", u.Disabled, "by", actor.Username)
	writeJSON(w, http.StatusOK, userResponse{User: toUserDTO(u)})
}

func (a *api) deleteUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	id, ok := userID(w, r)
	if !ok {
		return
	}
	if err := a.svc.DeleteUser(r.Context(), actor, id); err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "user deleted", "id", id, "by", actor.Username)
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) resetPassword(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	var req passwordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.respondError(w, r, err)
		return
	}
	id, ok := userID(w, r)
	if !ok {
		return
	}
	if err := a.svc.ResetPassword(r.Context(), actor, id, req.Password); err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "password reset", "id", id, "by", actor.Username)
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) revokeUserSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFrom(r.Context())
	id, ok := userID(w, r)
	if !ok {
		return
	}
	if err := a.svc.RevokeUserSessions(r.Context(), actor, id); err != nil {
		a.respondError(w, r, err)
		return
	}
	a.log.InfoContext(r.Context(), "user sessions revoked", "id", id, "by", actor.Username)
	if id == actor.ID {
		a.cookies.clear(w) // signed out here too
	}
	w.WriteHeader(http.StatusNoContent)
}

// userID parses the {id} path value. Anything but a canonical positive
// integer answers 404, like an unknown id.
func userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	s := r.PathValue("id")
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != s {
		writeError(w, http.StatusNotFound, "user not found")
		return 0, false
	}
	return id, true
}

// parseBool accepts exactly the JSON literals true and false, so missing,
// null and non-boolean values can share one error message.
func parseBool(raw json.RawMessage) (value, ok bool) {
	switch string(raw) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// tooManyAttempts answers 429 with Retry-After in whole seconds.
func tooManyAttempts(w http.ResponseWriter, retry time.Duration, msg string) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
	writeError(w, http.StatusTooManyRequests, msg)
}
