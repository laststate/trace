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

	"github.com/laststate/trace/internal/postmortem"
	"github.com/laststate/trace/internal/store"
)

// ChatAction is a button press forwarded from Slack or Discord.
type ChatAction struct {
	Action   string
	IssueID  string
	User     string
	Channel  string
	Option   string
	Platform string
}

func parseSilenceDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, fmt.Errorf("chatops: silence duration required")
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("chatops: invalid duration %q: %w", s, err)
	}
	if d <= 0 || d > 7*24*time.Hour {
		return 0, fmt.Errorf("chatops: duration out of range")
	}
	return d, nil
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
	value := p.Actions[0].Value
	// Silence buttons encode `<issue_id>|<duration>`; everything else is just id.
	id, option := value, ""
	if i := strings.IndexByte(value, '|'); i >= 0 {
		id, option = value[:i], value[i+1:]
	}
	return ChatAction{
		Action: p.Actions[0].ActionID, IssueID: id, Option: option,
		User: p.User.ID, Channel: p.Channel.ID, Platform: "slack",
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
	parts := strings.Split(p.Data.CustomID, ":")
	if len(parts) < 2 || len(parts) > 3 || parts[0] == "" || parts[1] == "" {
		return ChatAction{}, fmt.Errorf("chatops: invalid custom_id")
	}
	a := ChatAction{Action: parts[0], IssueID: parts[1], User: p.Member.User.ID, Channel: p.ChannelID, Platform: "discord"}
	if len(parts) == 3 {
		a.Option = parts[2]
	}
	return a, nil
}

func parseSlackCommand(command, text, user, channel string) ChatAction {
	fields := strings.Fields(text)
	a := ChatAction{User: user, Channel: channel}
	if len(fields) == 0 {
		return a
	}
	a.Action = fields[0]
	switch a.Action {
	case "silence":
		if len(fields) > 1 {
			a.IssueID = fields[1] // fingerprint for slash commands
		}
		if len(fields) > 2 {
			a.Option = fields[2]
		} else {
			a.Option = "1h"
		}
	case "fleet":
		if len(fields) > 1 {
			a.Option = fields[1]
		}
	case "issue":
		if len(fields) > 1 {
			a.IssueID = fields[1]
		}
	}
	return a
}

func (s *Server) publishChatAction(a ChatAction) {
	s.Events().Publish("issue_update", map[string]any{
		"issue_id": a.IssueID,
		"action":   a.Action,
		"user":     a.User,
		"at":       time.Now().UTC(),
	})
}

func (s *Server) chatIssue(r *http.Request, rawID string) (store.Project, uuid.UUID, error) {
	var zero store.Project
	id, err := uuid.Parse(rawID)
	if err != nil {
		return zero, uuid.Nil, fmt.Errorf("invalid issue id")
	}
	project, err := s.Store.DefaultProject(r.Context())
	if err != nil {
		return zero, uuid.Nil, fmt.Errorf("project unavailable")
	}
	return project, id, nil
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
		iss, err := s.Store.UpdateIssueStatus(r.Context(), project.ID, id, "resolved")
		if err != nil {
			return "could not resolve: " + err.Error()
		}
		s.publishChatAction(a)
		// Best-effort: keep the public status page in sync.
		_ = s.Store.RefreshPublicStatusPage(r.Context())
		// Best-effort auto-postmortem from Trace's own evidence.
		if _, perr := s.Store.CreatePostmortem(r.Context(), project.ID, id, postmortem.MinimalMarkdown(postmortem.IssueData{
			ID: iss.ID.String(), Title: iss.Title, Severity: iss.Severity, Fingerprint: iss.Fingerprint,
			EventCount: int(iss.EventCount), AffectedDevices: int(iss.AffectedDevices),
			FirstSeen: iss.FirstSeen.Format(time.RFC3339), LastSeen: iss.LastSeen.Format(time.RFC3339),
		}), "generated"); perr != nil {
			// resolution already happened; postmortem is supplementary
		}
		return "Issue resolved in Trace"
	case "ack":
		project, id, err := s.chatIssue(r, a.IssueID)
		if err != nil {
			return err.Error()
		}
		if err := s.Store.AcknowledgeIssue(r.Context(), project.ID, id, nil); err != nil {
			return "could not acknowledge: " + err.Error()
		}
		s.publishChatAction(a)
		return "Issue acknowledged in Trace"
	case "silence":
		project, id, err := s.chatIssue(r, a.IssueID)
		if err != nil {
			return err.Error()
		}
		d, err := parseSilenceDuration(a.Option)
		if err != nil {
			return err.Error()
		}
		if err := s.Store.SilenceIssue(r.Context(), project.ID, id, time.Now().Add(d)); err != nil {
			return "could not silence: " + err.Error()
		}
		s.publishChatAction(a)
		return fmt.Sprintf("Issue silenced for %s", d)
	case "assign":
		project, id, err := s.chatIssue(r, a.IssueID)
		if err != nil {
			return err.Error()
		}
		var userID uuid.UUID
		// Explicit Trace user id wins; otherwise resolve a mapped chat identity.
		if uid, perr := uuid.Parse(a.Option); perr == nil {
			userID = uid
		} else if uid, ok := s.Store.ResolveChatUser(r.Context(), project.ID, a.Platform, a.User); ok {
			userID = uid
		} else {
			return "assign needs a user id or a mapped chat user"
		}
		if _, err := s.Store.AssignIssue(r.Context(), project.ID, id, &userID); err != nil {
			return "could not assign: " + err.Error()
		}
		s.publishChatAction(a)
		return "Issue assigned in Trace"
	case "create_issue":
		project, err := s.Store.DefaultProject(r.Context())
		if err != nil {
			return "project unavailable"
		}
		title := a.Option
		if title == "" {
			title = "ChatOps incident"
		}
		iss, err := s.Store.CreateManualIssue(r.Context(), project.ID, title, "warning", "Opened from chat")
		if err != nil {
			return "could not create issue: " + err.Error()
		}
		s.publishChatAction(a)
		return fmt.Sprintf("Created issue %s", iss.ID)
	case "runbook":
		project, id, err := s.chatIssue(r, a.IssueID)
		if err != nil {
			return err.Error()
		}
		iss, err := s.Store.GetIssueForWorker(r.Context(), project.ID, id)
		if err != nil {
			return "issue not found"
		}
		owner, runbookURL, ok := s.Store.MatchRunbook(r.Context(), project.ID, iss.Fingerprint)
		if !ok {
			return "no runbook registered for this fingerprint"
		}
		return fmt.Sprintf("owner: %s\nrunbook: %s", owner, runbookURL)
	default:
		return "unknown action"
	}
}

func (s *Server) applySlackCommand(r *http.Request, a ChatAction) string {
	project, err := s.Store.DefaultProject(r.Context())
	if err != nil {
		return "project unavailable"
	}
	switch a.Action {
	case "silence":
		d, err := parseSilenceDuration(a.Option)
		if err != nil {
			return err.Error()
		}
		until := time.Now().Add(d)
		if id, perr := uuid.Parse(a.IssueID); perr == nil {
			err = s.Store.SilenceIssue(r.Context(), project.ID, id, until)
		} else {
			err = s.Store.SilenceIssueByFingerprint(r.Context(), project.ID, a.IssueID, until)
		}
		if err != nil {
			return "could not silence: " + err.Error()
		}
		s.publishChatAction(a)
		return fmt.Sprintf("Silenced %s for %s", a.IssueID, d)
	case "issue":
		id, err := uuid.Parse(a.IssueID)
		if err != nil {
			return "invalid issue id"
		}
		iss, err := s.Store.GetIssueForWorker(r.Context(), project.ID, id)
		if err != nil {
			return "issue not found"
		}
		return fmt.Sprintf("*%s*\nseverity=%s status=%s events=%d", iss.Title, iss.Severity, iss.Status, iss.EventCount)
	case "oncall":
		return "oncall routing is not configured in this deployment"
	case "fleet":
		return fmt.Sprintf("fleet view for release %s is not supported here; open Trace", a.Option)
	default:
		return "unknown command. Try `/trace issue <id>`, `/trace silence <fp> 2h`, `/trace oncall`, `/trace fleet <release>`"
	}
}

func (s *Server) apiChatOpsSlackCommand(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, 400, "bad_body", err.Error(), false)
		return
	}
	if err := verifySlackSignature(os.Getenv("TRACE_CHATOPS_SLACK_SIGNING_SECRET"), r, body); err != nil {
		writeErr(w, 401, "bad_signature", err.Error(), false)
		return
	}
	values, err := url.ParseQuery(string(body))
	if err != nil {
		writeErr(w, 400, "bad_payload", err.Error(), false)
		return
	}
	action := parseSlackCommand(values.Get("command"), values.Get("text"), values.Get("user_id"), values.Get("channel_id"))
	writeJSON(w, 200, map[string]any{"response_type": "ephemeral", "text": s.applySlackCommand(r, action)})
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

func verifyTelegramSecret(r *http.Request, secret string) bool {
	if secret == "" {
		return false
	}
	return hmac.Equal([]byte(secret), []byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")))
}

func (s *Server) apiChatOpsTelegram(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, 400, "bad_body", err.Error(), false)
		return
	}
	if !verifyTelegramSecret(r, os.Getenv("TRACE_CHATOPS_TELEGRAM_SECRET_TOKEN")) {
		writeErr(w, 401, "bad_secret", "invalid telegram secret token", false)
		return
	}
	var update struct {
		Message struct {
			Text string `json:"text"`
			From struct {
				ID int64 `json:"id"`
			} `json:"from"`
			Chat struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &update); err != nil || update.Message.Text == "" {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	// Telegram commands mirror the Slack slash-command shapes after /trace.
	text := strings.TrimPrefix(update.Message.Text, "/trace")
	action := parseSlackCommand("/trace", strings.TrimSpace(text), fmt.Sprint(update.Message.From.ID), fmt.Sprint(update.Message.Chat.ID))
	_ = s.applySlackCommand(r, action)
	writeJSON(w, 200, map[string]any{"ok": true})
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
	// Discord validates the endpoint by sending type=1 PING; answer type=1.
	var probe struct {
		Type int `json:"type"`
	}
	if json.Unmarshal(body, &probe) == nil && probe.Type == 1 {
		writeJSON(w, 200, map[string]any{"type": 1})
		return
	}
	action, err := parseDiscordAction(body)
	if err != nil {
		writeErr(w, 400, "bad_action", err.Error(), false)
		return
	}
	writeJSON(w, 200, map[string]any{"type": 4, "data": map[string]any{"content": s.applyChatAction(r, action), "flags": 64}})
}
