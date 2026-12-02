package api

import (
	"net/http/httptest"
	"testing"
)

func TestVerifyTelegramSecret(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/chatops/telegram", nil)
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "s3cret")
	if !verifyTelegramSecret(req, "s3cret") {
		t.Fatal("matching secret rejected")
	}
	if verifyTelegramSecret(req, "other") {
		t.Fatal("mismatched secret accepted")
	}
	empty := httptest.NewRequest("POST", "/api/chatops/telegram", nil)
	if verifyTelegramSecret(empty, "s3cret") {
		t.Fatal("missing header accepted")
	}
}
