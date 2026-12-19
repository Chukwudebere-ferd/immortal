package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"immortal/internal/store"
)

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// loginOrCreate is the single auth form's behaviour:
// unknown email -> create unverified account + send OTP; known email ->
// verify the password (unverified accounts get a fresh OTP instead).
func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	email := NormalizeEmail(req.Email)
	if !validEmail(email) || len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("Enter a valid email and a password of at least %d characters.", minPasswordLen))
		return
	}
	ctx := r.Context()

	user, err := h.store.GetUserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		hash, err := HashPassword(req.Password)
		if err != nil {
			slog.Error("hash password", "err", err)
			writeError(w, http.StatusInternalServerError, errServer)
			return
		}
		user, err = h.store.CreateUser(ctx, email, hash)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, errServer)
			return
		}
		if err != nil {
			// Lost a race with a concurrent signup: reload and fall through to login.
			user, err = h.store.GetUserByEmail(ctx, email)
			if err != nil {
				slog.Error("reload user after create conflict", "err", err)
				writeError(w, http.StatusInternalServerError, errServer)
				return
			}
		} else {
			h.requireVerification(w, r, email)
			return
		}
	} else if err != nil {
		slog.Error("get user", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}

	if user.PasswordHash == "" {
		writeError(w, http.StatusUnauthorized, "This account uses GitHub or Google sign-in. Use that button above.")
		return
	}
	if !VerifyPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "Invalid email or password.")
		return
	}
	if !user.EmailVerified {
		h.requireVerification(w, r, email)
		return
	}
	h.signIn(w, r, user)
}

// requireVerification issues a fresh OTP code and points the browser at the OTP page.
func (h *Handler) requireVerification(w http.ResponseWriter, r *http.Request, email string) {
	if err := h.issueOTP(r.Context(), email); err != nil {
		if errors.Is(err, ErrMailNotConfigured) {
			writeError(w, http.StatusServiceUnavailable,
				"Your account is saved, but verification email isn't configured yet. Ask the admin to finish the Resend setup, then sign in again.")
			return
		}
		slog.Error("issue otp", "err", err)
		writeError(w, http.StatusInternalServerError, "Couldn't send the verification email. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "verified": false,
		"redirect": "/auth/otp/?email=" + url.QueryEscape(email),
	})
}

func (h *Handler) issueOTP(ctx context.Context, email string) error {
	code, err := generateOTPCode()
	if err != nil {
		return err
	}
	if err := h.store.CreateOTP(ctx, email, hashOTP(email, code), time.Now().Add(otpTTL)); err != nil {
		return err
	}
	return h.sendOTPEmail(ctx, email, code)
}

// signIn starts a session and reports the role-based redirect (admins land on /admin/).
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request, user store.User) {
	if err := h.startSession(w, r, user); err != nil {
		slog.Error("start session", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	redirect := "/dashboard/"
	if h.roleFor(user.Email) == "admin" {
		redirect = "/admin/"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "verified": true, "role": h.roleFor(user.Email), "redirect": redirect,
	})
}

func (h *Handler) handleOTPSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := NormalizeEmail(req.Email)
	ctx := r.Context()
	user, err := h.store.GetUserByEmail(ctx, email)
	if err != nil || user.EmailVerified {
		// Generic OK: never reveal whether the account exists or is verified.
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if latest, err := h.store.LatestOTP(ctx, email); err == nil {
		if wait := otpCooldown - time.Since(latest.CreatedAt); wait > 0 {
			writeError(w, http.StatusTooManyRequests,
				fmt.Sprintf("Please wait %d seconds before requesting another code.", int(wait.Seconds())+1))
			return
		}
	}
	if err := h.issueOTP(ctx, email); err != nil {
		if errors.Is(err, ErrMailNotConfigured) {
			writeError(w, http.StatusServiceUnavailable, "Email isn't configured yet, so codes can't be sent.")
			return
		}
		slog.Error("resend otp", "err", err)
		writeError(w, http.StatusInternalServerError, "Couldn't send a new code. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) handleOTPVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := NormalizeEmail(req.Email)
	ctx := r.Context()
	invalid := func(msg string) { writeError(w, http.StatusBadRequest, msg) }

	user, err := h.store.GetUserByEmail(ctx, email)
	if err != nil {
		invalid("That code isn't valid. Request a new one.")
		return
	}
	if user.EmailVerified {
		invalid("This email is already verified. Sign in with your password.")
		return
	}
	otp, err := h.store.LatestOTP(ctx, email)
	if err != nil || otp.Used || time.Now().After(otp.ExpiresAt) {
		invalid("That code has expired. Request a new one.")
		return
	}
	if otp.Attempts >= otpMaxAttempts {
		_ = h.store.InvalidateOTP(ctx, otp.ID)
		invalid("Too many incorrect tries. Request a new code.")
		return
	}
	if subtle.ConstantTimeCompare([]byte(hashOTP(email, req.Code)), []byte(otp.CodeHash)) != 1 {
		attempts, err := h.store.BumpOTPAttempts(ctx, otp.ID)
		if err == nil && attempts >= otpMaxAttempts {
			_ = h.store.InvalidateOTP(ctx, otp.ID)
			invalid("Too many incorrect tries. Request a new code.")
			return
		}
		invalid("Incorrect code.")
		return
	}
	if err := h.store.InvalidateOTP(ctx, otp.ID); err != nil {
		slog.Error("invalidate otp", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	if err := h.store.MarkEmailVerifiedByEmail(ctx, email); err != nil {
		slog.Error("mark verified", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	user.EmailVerified = true
	h.signIn(w, r, user)
}

func (h *Handler) handleForgot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	// Always the same response, whether or not the account exists.
	email := NormalizeEmail(req.Email)
	ctx := r.Context()
	if validEmail(email) {
		if user, err := h.store.GetUserByEmail(ctx, email); err == nil {
			if token, err := newToken(); err == nil {
				if err := h.store.CreateReset(ctx, user.ID, hashToken(token), time.Now().Add(resetTTL)); err != nil {
					slog.Error("create reset", "err", err)
				} else if err := h.sendResetEmail(ctx, email, token); err != nil {
					slog.Error("send reset email", "err", err)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) handleReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Token == "" || len(req.NewPassword) < minPasswordLen {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("Enter a new password of at least %d characters.", minPasswordLen))
		return
	}
	ctx := r.Context()
	resetID, userID, err := h.store.ResetOwner(ctx, hashToken(req.Token))
	if err != nil {
		writeError(w, http.StatusBadRequest, "This reset link is invalid or expired. Request a new one.")
		return
	}
	hash, err := HashPassword(req.NewPassword)
	if err != nil {
		slog.Error("hash password", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	if err := h.store.SetPasswordHash(ctx, userID, hash); err != nil {
		slog.Error("set password", "err", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	_ = h.store.UseReset(ctx, resetID)
	_ = h.store.MarkEmailVerifiedByID(ctx, userID) // proving inbox ownership verifies the email
	_ = h.store.DeleteUserSessions(ctx, userID)    // old sessions die with the old password
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": "/auth/"})
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	u, err := h.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Not signed in.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": u.Email, "role": h.roleFor(u.Email)})
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		_ = h.store.DeleteSession(r.Context(), hashToken(c.Value))
	}
	h.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
