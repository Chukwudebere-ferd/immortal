package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"immortal/internal/store"
)

// GitHub/Google OAuth via stdlib HTTP only (no oauth2 dependency).
// Only provider-verified emails are trusted.

func (h *Handler) githubConfigured() bool {
	return h.cfg.GitHubClientID != "" && h.cfg.GitHubClientSecret != ""
}

func (h *Handler) googleConfigured() bool {
	return h.cfg.GoogleClientID != "" && h.cfg.GoogleClientSecret != ""
}

func (h *Handler) callbackURL(provider string) string {
	return strings.TrimRight(h.cfg.BaseURL, "/") + "/api/auth/" + provider + "/callback"
}

func oauthFail(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/auth/?error="+code, http.StatusFound)
}

func (h *Handler) setStateCookie(w http.ResponseWriter, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    state,
		Path:     "/api/auth",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   cookieSecure(h.cfg.BaseURL),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) checkState(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(stateCookie)
	if err != nil || c.Value == "" || c.Value != r.URL.Query().Get("state") {
		oauthFail(w, r, "oauth_state")
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: "", Path: "/api/auth", MaxAge: -1,
		HttpOnly: true, Secure: cookieSecure(h.cfg.BaseURL), SameSite: http.SameSiteLaxMode,
	})
	return true
}

func (h *Handler) handleGitHubStart(w http.ResponseWriter, r *http.Request) {
	if !h.githubConfigured() {
		oauthFail(w, r, "oauth_not_configured")
		return
	}
	state, err := newToken()
	if err != nil {
		oauthFail(w, r, "oauth_failed")
		return
	}
	h.setStateCookie(w, state)
	q := url.Values{
		"client_id":    {h.cfg.GitHubClientID},
		"redirect_uri": {h.callbackURL("github")},
		"scope":        {"user:email"},
		"state":        {state},
	}
	http.Redirect(w, r, "https://github.com/login/oauth/authorize?"+q.Encode(), http.StatusFound)
}

func (h *Handler) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if !h.googleConfigured() {
		oauthFail(w, r, "oauth_not_configured")
		return
	}
	state, err := newToken()
	if err != nil {
		oauthFail(w, r, "oauth_failed")
		return
	}
	h.setStateCookie(w, state)
	q := url.Values{
		"client_id":     {h.cfg.GoogleClientID},
		"redirect_uri":  {h.callbackURL("google")},
		"response_type": {"code"},
		"scope":         {"openid email"},
		"state":         {state},
		"prompt":        {"select_account"},
	}
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (h *Handler) handleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	if !h.githubConfigured() || r.URL.Query().Get("code") == "" {
		oauthFail(w, r, "oauth_failed")
		return
	}
	if !h.checkState(w, r) {
		return
	}
	ctx := r.Context()
	token, err := h.exchangeToken(ctx,
		"https://github.com/login/oauth/access_token",
		url.Values{
			"client_id":     {h.cfg.GitHubClientID},
			"client_secret": {h.cfg.GitHubClientSecret},
			"code":          {r.URL.Query().Get("code")},
			"redirect_uri":  {h.callbackURL("github")},
		}, true)
	if err != nil {
		slog.Error("github token exchange", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	var ghUser struct {
		ID int64 `json:"id"`
	}
	if err := h.getJSON(ctx, "https://api.github.com/user", token, &ghUser); err != nil || ghUser.ID == 0 {
		slog.Error("github user", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := h.getJSON(ctx, "https://api.github.com/user/emails", token, &emails); err != nil {
		slog.Error("github emails", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	email := ""
	for _, e := range emails {
		if e.Primary && e.Verified {
			email = e.Email
			break
		}
	}
	if email == "" {
		for _, e := range emails {
			if e.Verified {
				email = e.Email
				break
			}
		}
	}
	if email == "" {
		oauthFail(w, r, "oauth_email")
		return
	}
	h.finishOAuth(w, r, "github", strconv.FormatInt(ghUser.ID, 10), NormalizeEmail(email))
}

func (h *Handler) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if !h.googleConfigured() || r.URL.Query().Get("code") == "" {
		oauthFail(w, r, "oauth_failed")
		return
	}
	if !h.checkState(w, r) {
		return
	}
	ctx := r.Context()
	token, err := h.exchangeToken(ctx,
		"https://oauth2.googleapis.com/token",
		url.Values{
			"client_id":     {h.cfg.GoogleClientID},
			"client_secret": {h.cfg.GoogleClientSecret},
			"code":          {r.URL.Query().Get("code")},
			"redirect_uri":  {h.callbackURL("google")},
			"grant_type":    {"authorization_code"},
		}, false)
	if err != nil {
		slog.Error("google token exchange", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := h.getJSON(ctx, "https://openidconnect.googleapis.com/v1/userinfo", token, &info); err != nil || info.Sub == "" {
		slog.Error("google userinfo", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	if !info.EmailVerified || info.Email == "" {
		oauthFail(w, r, "oauth_email")
		return
	}
	h.finishOAuth(w, r, "google", info.Sub, NormalizeEmail(info.Email))
}

// finishOAuth finds or creates the account for a verified provider email,
// links the provider identity, starts a session, and redirects by role.
func (h *Handler) finishOAuth(w http.ResponseWriter, r *http.Request, provider, providerID, email string) {
	ctx := r.Context()
	var user store.User
	var err error
	switch provider {
	case "github":
		user, err = h.store.GetUserByGitHubID(ctx, providerID)
	default:
		user, err = h.store.GetUserByGoogleSub(ctx, providerID)
	}
	if errors.Is(err, store.ErrNotFound) {
		user, err = h.store.GetUserByEmail(ctx, email)
	}
	if errors.Is(err, store.ErrNotFound) {
		gh, gs := "", ""
		if provider == "github" {
			gh = providerID
		} else {
			gs = providerID
		}
		user, err = h.store.CreateOAuthUser(ctx, email, gh, gs)
	}
	if err != nil {
		slog.Error("oauth find-or-create user", "provider", provider, "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	// Link the provider identity to an existing account, once.
	if provider == "github" && user.GitHubID == "" {
		if err := h.store.LinkGitHub(ctx, user.ID, providerID); err != nil {
			slog.Error("link github", "err", err)
			oauthFail(w, r, "oauth_failed")
			return
		}
		user.GitHubID = providerID
	}
	if provider == "google" && user.GoogleSub == "" {
		if err := h.store.LinkGoogle(ctx, user.ID, providerID); err != nil {
			slog.Error("link google", "err", err)
			oauthFail(w, r, "oauth_failed")
			return
		}
		user.GoogleSub = providerID
	}
	// A provider-verified email proves inbox ownership.
	_ = h.store.MarkEmailVerifiedByID(ctx, user.ID)

	if err := h.startSession(w, r, user); err != nil {
		slog.Error("oauth start session", "err", err)
		oauthFail(w, r, "oauth_failed")
		return
	}
	target := "/dashboard/"
	if h.roleFor(user.Email) == "admin" {
		target = "/admin/"
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) exchangeToken(ctx context.Context, endpoint string, form url.Values, jsonAccept bool) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if jsonAccept {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", errors.New("token endpoint status " + strconv.Itoa(resp.StatusCode) + ": " + string(body))
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("empty access_token")
	}
	return out.AccessToken, nil
}

func (h *Handler) getJSON(ctx context.Context, endpoint, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return errors.New("endpoint status " + strconv.Itoa(resp.StatusCode) + ": " + string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
