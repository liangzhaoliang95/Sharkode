package main

import "testing"

func TestSMTPSettings(t *testing.T) {
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_HOST", "smtp.example.org")
	t.Setenv("SMTP_USER", "sender@example.org")
	t.Setenv("SMTP_FROM", "")
	t.Setenv("SMTP_PORT", "465")
	if smtpReady() {
		t.Fatal("missing password")
	}
	t.Setenv("SMTP_PASSWORD", "test$#")
	for _, port := range []string{"465", "587"} {
		t.Setenv("SMTP_PORT", port)
		s, err := readSMTP()
		if err != nil || s.from != s.user || s.password != "test$#" {
			t.Fatal("SMTP settings")
		}
	}
	t.Setenv("SMTP_PORT", "25")
	if smtpReady() {
		t.Fatal("plaintext port accepted")
	}
}
