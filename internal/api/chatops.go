package api

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ChatAction is a button press forwarded from Slack or Discord.
type ChatAction struct {
	Action  string
	IssueID string
	User    string
	Channel string
}

func verifySlackSignature(secret string, r *http.Request, body []byte) error {
	if secret == "" {
		return fmt.Errorf("chatops: slack signing secret not configured")
	}
	ts := r.Header.Get("X-Slack-Request-Timestamp")
	stamp, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Since(time.Unix(stamp, 0)) > 5*time.Minute || time.Until(time.Unix(stamp, 0)) > 5*time.Minute {
		return fmt.Errorf("chatops: stale or invalid timestamp")
	}
	base := "v0:" + ts + ":"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(base))
	mac.Write(body)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Slack-Signature"))) {
		return fmt.Errorf("chatops: bad slack signature")
	}
	return nil
}

func verifyDiscordSignature(publicKeyHex string, r *http.Request, body []byte) error {
	key, err := hex.DecodeString(publicKeyHex)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("chatops: discord public key not configured")
	}
	sig, err := hex.DecodeString(r.Header.Get("X-Signature-Ed25519"))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("chatops: bad discord signature header")
	}
	ts := r.Header.Get("X-Signature-Timestamp")
	if ts == "" {
		return fmt.Errorf("chatops: missing discord timestamp")
	}
	if !ed25519.Verify(ed25519.PublicKey(key), []byte(ts+string(body)), sig) {
		return fmt.Errorf("chatops: bad discord signature")
	}
	return nil
}

func parseSlackAction(payload []byte) (ChatAction, error) {
	var p struct {
		Actions []struct {
			ActionID string `json:"action_id"`
			Value    string `json:"value"`
		} `json:"actions"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Channel struct {
			ID string `json:"id"`
		} `json:"channel"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return ChatAction{}, err
	}
	if len(p.Actions) == 0 || p.Actions[0].ActionID == "" {
		return ChatAction{}, fmt.Errorf("chatops: no action")
	}
	return ChatAction{
		Action: p.Actions[0].ActionID, IssueID: p.Actions[0].Value,
		User: p.User.ID, Channel: p.Channel.ID,
	}, nil
}

func parseDiscordAction(body []byte) (ChatAction, error) {
	var p struct {
		Type int `json:"type"`
		Data struct {
			CustomID string `json:"custom_id"`
		} `json:"data"`
		Member struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"member"`
		ChannelID string `json:"channel_id"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return ChatAction{}, err
	}
	parts := strings.SplitN(p.Data.CustomID, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ChatAction{}, fmt.Errorf("chatops: invalid custom_id")
	}
	return ChatAction{Action: parts[0], IssueID: parts[1], User: p.Member.User.ID, Channel: p.ChannelID}, nil
}

func (s *Server) applyChatAction(r *http.Request, a ChatAction) string {
	switch a.Action {
	case "resolve":
		id, err := uuid.Parse(a.IssueID)
		if err != nil {
			return "invalid issue id"
		}
		project, err := s.Store.DefaultProject(r.Context())
		if err != nil {
			return "project unavailable"
		}
		if _, err := s.Store.UpdateIssueStatus(r.Context(), project.ID, id, "resolved"); err != nil {
			return "could not resolve: " + err.Error()
		}
		return "Issue resolved in Trace"
	case "ack", "assign", "silence", "create_issue", "runbook":
		// These need fields that are not on the issues table yet. Report the
		// limitation instead of pretending the action was applied.
		return fmt.Sprintf("%s is not supported by this deployment", a.Action)
	default:
		return "unknown action"
	}
}

func (s *Server) apiChatOpsSlack(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, 400, "bad_body", err.Error(), false)
		return
	}
	if err := verifySlackSignature(os.Getenv("TRACE_CHATOPS_SLACK_SIGNING_SECRET"), r, body); err != nil {
		writeErr(w, 401, "bad_signature", err.Error(), false)
		return
	}
	payload := body
	if strings.HasPrefix(string(body), "payload=") {
		values, err := url.ParseQuery(string(body))
		if err != nil || values.Get("payload") == "" {
			writeErr(w, 400, "bad_payload", "invalid form payload", false)
			return
		}
		payload = []byte(values.Get("payload"))
	}
	action, err := parseSlackAction(payload)
	if err != nil {
		writeErr(w, 400, "bad_action", err.Error(), false)
		return
	}
	writeJSON(w, 200, map[string]any{"text": s.applyChatAction(r, action), "response_type": "ephemeral"})
}

func (s *Server) apiChatOpsDiscord(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, 400, "bad_body", err.Error(), false)
		return
	}
	if err := verifyDiscordSignature(os.Getenv("TRACE_CHATOPS_DISCORD_PUBLIC_KEY"), r, body); err != nil {
		writeErr(w, 401, "bad_signature", err.Error(), false)
		return
	}
	action, err := parseDiscordAction(body)
	if err != nil {
		writeErr(w, 400, "bad_action", err.Error(), false)
		return
	}
	writeJSON(w, 200, map[string]any{"type": 4, "data": map[string]any{"content": s.applyChatAction(r, action), "flags": 64}})
}
