package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestVerifySlackSignature(t *testing.T) {
	secret := "signing-secret"
	body := []byte(`{"type":"block_actions"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(body)
	sig := "v0=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest("POST", "/api/chatops/slack", bytes.NewReader(body))
	req.Header.Set("X-Slack-Request-Timestamp", ts)
	req.Header.Set("X-Slack-Signature", sig)
	if err := verifySlackSignature(secret, req, body); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}

	req.Header.Set("X-Slack-Signature", "v0=bad")
	if err := verifySlackSignature(secret, req, body); err == nil {
		t.Fatal("invalid signature accepted")
	}
}

func TestVerifySlackRejectsOldTimestamp(t *testing.T) {
	secret := "s"
	body := []byte("{}")
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + old + ":"))
	mac.Write(body)
	req := httptest.NewRequest("POST", "/api/chatops/slack", bytes.NewReader(body))
	req.Header.Set("X-Slack-Request-Timestamp", old)
	req.Header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
	if err := verifySlackSignature(secret, req, body); err == nil {
		t.Fatal("stale timestamp accepted")
	}
}

func TestVerifyDiscordSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"type":3}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := hex.EncodeToString(ed25519.Sign(priv, []byte(ts+string(body))))
	req := httptest.NewRequest("POST", "/api/chatops/discord", bytes.NewReader(body))
	req.Header.Set("X-Signature-Timestamp", ts)
	req.Header.Set("X-Signature-Ed25519", sig)
	if err := verifyDiscordSignature(hex.EncodeToString(pub), req, body); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(make([]byte, ed25519.SignatureSize)))
	if err := verifyDiscordSignature(hex.EncodeToString(pub), req, body); err == nil {
		t.Fatal("invalid signature accepted")
	}
}

func TestParseSlackAction(t *testing.T) {
	payload := []byte(`{"actions":[{"action_id":"resolve","value":"11111111-1111-1111-1111-111111111111"}],"user":{"id":"U1"},"channel":{"id":"C1"}}`)
	a, err := parseSlackAction(payload)
	if err != nil {
		t.Fatal(err)
	}
	if a.Action != "resolve" || a.IssueID == "" || a.User != "U1" || a.Channel != "C1" {
		t.Fatalf("action = %+v", a)
	}
}

func TestParseDiscordAction(t *testing.T) {
	body := []byte(`{"type":3,"data":{"custom_id":"ack:11111111-1111-1111-1111-111111111111"},"member":{"user":{"id":"U2"}},"channel_id":"C2"}`)
	a, err := parseDiscordAction(body)
	if err != nil {
		t.Fatal(err)
	}
	if a.Action != "ack" || a.IssueID == "" || a.User != "U2" || a.Channel != "C2" {
		t.Fatalf("action = %+v", a)
	}
}
