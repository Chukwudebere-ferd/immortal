package auth

import "testing"

func TestIsAdmin(t *testing.T) {
	cases := []struct {
		email, admin string
		want         bool
	}{
		{"admin@example.com", "admin@example.com", true},
		{"Admin@Example.COM", "admin@example.com", true},
		{" admin@example.com ", "ADMIN@example.com", true},
		{"user@example.com", "admin@example.com", false},
		{"admin@example.com", "", false}, // unset env: nobody is admin
		{"", "admin@example.com", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := IsAdmin(c.email, c.admin); got != c.want {
			t.Errorf("IsAdmin(%q, %q) = %v, want %v", c.email, c.admin, got, c.want)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail("  User@Example.COM\t"); got != "user@example.com" {
		t.Errorf("NormalizeEmail = %q", got)
	}
}

func TestPasswordHashVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Error("correct password rejected")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Error("wrong password accepted")
	}
	if VerifyPassword("not-a-real-hash", "whatever") {
		t.Error("malformed hash accepted")
	}
	other, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if other == hash {
		t.Error("salts must differ between hashes")
	}
}

func TestGenerateOTPCode(t *testing.T) {
	for range 50 {
		code, err := generateOTPCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 6 {
			t.Fatalf("code %q is not 6 digits", code)
		}
		for _, ch := range code {
			if ch < '0' || ch > '9' {
				t.Fatalf("code %q contains a non-digit", code)
			}
		}
	}
}

func TestCookieSecure(t *testing.T) {
	if !cookieSecure("https://immortal.example.com") {
		t.Error("https BASE_URL must set Secure cookies")
	}
	if cookieSecure("http://127.0.0.1:8080") {
		t.Error("http localhost BASE_URL must not force Secure cookies")
	}
}
