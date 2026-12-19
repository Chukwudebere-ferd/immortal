package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Outgoing mail goes through Resend's HTTP API (no SDK dependency).
var ErrMailNotConfigured = errors.New("email not configured (set RESEND_API_KEY and RESEND_FROM)")

func (h *Handler) SendEmail(ctx context.Context, to, subject, text string) error {
	if h.cfg.ResendAPIKey == "" || h.cfg.ResendFrom == "" {
		return ErrMailNotConfigured
	}
	payload, err := json.Marshal(map[string]any{
		"from":    h.cfg.ResendFrom,
		"to":      []string{to},
		"subject": subject,
		"text":    text,
	})
	if err != nil {
		return err
	}
	// One Idempotency-Key for every attempt: if a response is lost after
	// Resend accepted the mail, the retry is deduplicated instead of double-sent.
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return err
	}
	idempotencyKey := hex.EncodeToString(keyBytes)

	// Retry transport errors (e.g. transient DNS failures) and HTTP 5xx with
	// backoff. HTTP 4xx (bad key/address) won't heal by retrying — fail fast.
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.resendURL, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+h.cfg.ResendAPIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)

		resp, err := h.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		lastErr = fmt.Errorf("resend: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		if resp.StatusCode < 500 {
			return lastErr
		}
	}
	return lastErr
}

func (h *Handler) sendOTPEmail(ctx context.Context, email, code string) error {
	return h.SendEmail(ctx, email, "Your Immortal verification code",
		fmt.Sprintf("Your Immortal verification code is %s.\n\nIt expires in 10 minutes. "+
			"If you didn't create an account, ignore this email.\n", code))
}

func (h *Handler) sendResetEmail(ctx context.Context, email, token string) error {
	link := strings.TrimRight(h.cfg.BaseURL, "/") + "/auth/reset/?token=" + token
	return h.SendEmail(ctx, email, "Reset your Immortal password",
		"Choose a new password here:\n\n"+link+"\n\nThis link expires in 30 minutes and can be used once. "+
			"If you didn't request it, ignore this email.\n")
}
