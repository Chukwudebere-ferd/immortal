package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func testHandler(url string) *Handler {
	return &Handler{
		cfg:       Config{ResendAPIKey: "re_test", ResendFrom: "Immortal <no-reply@example.com>"},
		client:    http.DefaultClient,
		resendURL: url,
	}
}

// 5xx twice, then success: SendEmail must retry to 200 and reuse one Idempotency-Key.
func TestSendEmailRetriesOn5xx(t *testing.T) {
	var attempts atomic.Int32
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := testHandler(srv.URL).SendEmail(context.Background(), "user@example.com", "hi", "body")
	if err != nil {
		t.Fatalf("SendEmail err = %v, want nil after retries", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
	if keys[0] == "" || keys[0] != keys[1] || keys[1] != keys[2] {
		t.Errorf("Idempotency-Key must be identical on retries, got %v", keys)
	}
}

// 4xx is not retryable: exactly one attempt.
func TestSendEmailNoRetryOn4xx(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	err := testHandler(srv.URL).SendEmail(context.Background(), "user@example.com", "hi", "body")
	if err == nil {
		t.Fatal("SendEmail err = nil, want error on 401")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1 (no retry on 4xx)", got)
	}
}
