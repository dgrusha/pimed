package httpapi

import (
	"errors"
	"net/http"

	"pimed/internal/app"
	"pimed/internal/domain/feature"
	"pimed/internal/domain/user"
)

// respondError maps application/domain errors to HTTP responses. Unexpected
// errors are logged and reported as 500 without details.
func (a *api) respondError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		ve *user.ValidationError
		re *requestError
	)
	switch {
	case errors.As(err, &re):
		writeError(w, re.status, re.msg)
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, ve.Message)
	case errors.Is(err, user.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid username or password")
	case errors.Is(err, app.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, app.ErrForbidden):
		writeError(w, http.StatusForbidden, "admin privileges required")
	case errors.Is(err, app.ErrInvalidSetupCode):
		writeError(w, http.StatusForbidden, "invalid setup code")
	case errors.Is(err, app.ErrWrongPassword):
		writeError(w, http.StatusForbidden, "current password is incorrect")
	case errors.Is(err, user.ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, app.ErrSelfAction):
		writeError(w, http.StatusConflict, "you cannot disable or delete your own account")
	case errors.Is(err, app.ErrOwnPassword):
		writeError(w, http.StatusConflict, "use your account page to change your own password")
	case errors.Is(err, user.ErrLastAdmin):
		writeError(w, http.StatusConflict, "at least one active admin must remain")
	case errors.Is(err, feature.ErrUnknown):
		writeError(w, http.StatusNotFound, "unknown feature")
	case errors.Is(err, user.ErrSetupCompleted):
		writeError(w, http.StatusConflict, "setup already completed")
	case errors.Is(err, user.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username already taken")
	case errors.Is(err, user.ErrHasherBusy):
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "server busy, try again")
	default:
		a.log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
