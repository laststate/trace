package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/laststate/trace/internal/store"
)

var publicStatusRateLimiter = newRateLimiter(120, 5000)

func (s *Server) limitPublicStatus(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !publicStatusRateLimiter.allow(clientIP(r)) {
			w.Header().Set("Retry-After", "60")
			writeJSONError(w, http.StatusTooManyRequests, "rate_limited", "too many status page requests")
			return
		}
		next(w, r)
	}
}

func (s *Server) publicStatusJSON(w http.ResponseWriter, r *http.Request) {
	projection, err := s.statusProjection(r)
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30, stale-while-revalidate=30")
	writeJSON(w, http.StatusOK, projection)
}

func (s *Server) publicStatusPage(w http.ResponseWriter, r *http.Request) {
	projection, err := s.statusProjection(r)
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	const page = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.Page.Title}}</title>
<style>body{font:16px system-ui,sans-serif;max-width:900px;margin:3rem auto;padding:0 1rem;color:#17212b;background:#f7f9fb}
.card{background:white;border:1px solid #dce3e8;border-radius:12px;padding:1rem 1.25rem;margin:1rem 0}
.status{font-weight:700;text-transform:capitalize}.operational{color:#16803c}.degraded{color:#a45d00}.down{color:#b42318}.maintenance{color:#475467}
small{color:#667085}</style></head><body>
<header><h1>{{.Page.Title}}</h1><p>Overall status: <span class="status {{.Overall}}">{{.Overall}}</span></p>
<small>Verified by LastState Trace telemetry · Updated {{.Generated.Format "2006-01-02 15:04 UTC"}}</small></header>
{{if .Notice}}<p role="status">{{.Notice}}</p>{{end}}
<h2>Components</h2>{{range .Components}}<section class="card"><strong>{{.Name}}</strong> — <span class="status {{.Status}}">{{.Status}}</span>
{{if .Uptime}}<p>30-day uptime (from recorded incidents): {{printf "%.2f" .Uptime}}%</p>{{end}}</section>{{else}}<p>No components are configured.</p>{{end}}
<h2>Incident history</h2>{{range .Incidents}}<section class="card"><strong>{{.Title}}</strong> — {{.Status}}<p>{{.Severity}} · started {{.StartedAt.Format "2006-01-02 15:04 UTC"}}</p>
{{range .Updates}}<p>{{.Status}}: {{.Message}} <small>{{.CreatedAt.Format "2006-01-02 15:04 UTC"}}</small></p>{{end}}</section>{{else}}<p>No incidents reported.</p>{{end}}
<p><a href="/public/status/{{.Page.Slug}}/feed.rss">RSS feed</a></p>
<form method="post" action="/public/status/{{.Page.Slug}}/subscribe"><label>Email for incident updates
<input type="email" name="email" required><button type="submit">Subscribe</button></label></form>
</body></html>`
	tmpl, err := template.New("status").Parse(page)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "render_error", "failed to render status page", false)
		return
	}
	notice := ""
	switch r.URL.Query().Get("subscription") {
	case "pending":
		notice = "Check your email to confirm the subscription."
	case "verified":
		notice = "Your subscription is confirmed."
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if notice != "" {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=30, stale-while-revalidate=30")
	}
	data := struct {
		store.PublicStatusProjection
		Notice string
	}{PublicStatusProjection: projection, Notice: notice}
	if err := tmpl.Execute(w, data); err != nil {
		s.Log.Error("render status page", "err", err)
	}
}

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	GUID        string `xml:"guid"`
}

func (s *Server) publicStatusFeed(w http.ResponseWriter, r *http.Request) {
	projection, err := s.statusProjection(r)
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	base := strings.TrimRight(s.Cfg.PublicURL, "/")
	pageURL := base + "/status/" + url.PathEscape(projection.Page.Slug)
	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title: projection.Page.Title + " status updates",
			Link:  pageURL, Description: "Public LastState Trace status and incident updates.",
			Items: make([]rssItem, 0, len(projection.Incidents)),
		},
	}
	for _, incident := range projection.Incidents {
		description := incident.Severity + " — " + incident.Status
		if len(incident.Updates) > 0 {
			description += ": " + incident.Updates[len(incident.Updates)-1].Message
		}
		feed.Channel.Items = append(feed.Channel.Items, rssItem{
			Title: incident.Title, Link: pageURL, Description: description,
			PubDate: incident.StartedAt.UTC().Format(time.RFC1123Z), GUID: incident.ID.String(),
		})
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = io.WriteString(w, xml.Header)
	encoder := xml.NewEncoder(w)
	encoder.Indent("", "  ")
	if err := encoder.Encode(feed); err != nil {
		s.Log.Error("encode status RSS feed", "err", err)
	}
}

func (s *Server) subscribeStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil || s.Mailer == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable", "status subscriptions are not configured", false)
		return
	}
	page, err := s.Store.StatusPageBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	var email string
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType == "application/json" {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Email string `json:"email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body", "invalid subscription request", false)
			return
		}
		email = body.Email
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body", "invalid subscription request", false)
			return
		}
		email = r.FormValue("email")
	}
	address, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || !strings.EqualFold(address.Address, strings.TrimSpace(email)) {
		writeErr(w, http.StatusBadRequest, "invalid_email", "valid email required", false)
		return
	}
	email = strings.ToLower(address.Address)
	verifyToken, err := randomStatusToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token_error", "could not create subscription", false)
		return
	}
	unsubscribeToken, err := randomStatusToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token_error", "could not create subscription", false)
		return
	}
	verified, err := s.Store.CreateStatusSubscriber(
		r.Context(), page.ProjectID, email, statusTokenHash(verifyToken),
		statusTokenHash(unsubscribeToken), time.Now().Add(24*time.Hour),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "could not create subscription", false)
		return
	}
	if !verified {
		base := strings.TrimRight(s.Cfg.PublicURL, "/")
		verifyURL := base + "/public/status/" + url.PathEscape(page.Slug) +
			"/subscribe/verify?token=" + url.QueryEscape(verifyToken)
		unsubscribeURL := base + "/public/status/" + url.PathEscape(page.Slug) +
			"/unsubscribe?token=" + url.QueryEscape(unsubscribeToken)
		if err := s.Mailer.SendStatusSubscribeEmail(r.Context(), email, verifyURL, unsubscribeURL); err != nil {
			s.Log.Error("send status subscription verification", "err", err)
			writeErr(w, http.StatusServiceUnavailable, "mail_error", "could not send verification email", false)
			return
		}
	}
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/status/"+url.PathEscape(page.Slug)+"?subscription=pending", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"message": "If the address can be subscribed, a verification email has been sent."})
}

func (s *Server) verifyStatusSubscription(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if r.Method == http.MethodGet {
		if !validStatusToken(token) {
			writeErr(w, http.StatusBadRequest, "invalid_token", "subscription token is invalid", false)
			return
		}
		writeStatusTokenConfirmation(w, r, "Confirm status updates", "Confirm subscription", "subscribe/verify", token)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "invalid subscription confirmation", false)
		return
	}
	token = r.FormValue("token")
	if !validStatusToken(token) || s.Store == nil {
		writeErr(w, http.StatusBadRequest, "invalid_token", "subscription token is required", false)
		return
	}
	err := s.Store.VerifyStatusSubscriber(r.Context(), r.PathValue("slug"), statusTokenHash(token))
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	http.Redirect(w, r, "/status/"+url.PathEscape(r.PathValue("slug"))+"?subscription=verified", http.StatusSeeOther)
}

func (s *Server) unsubscribeStatusSubscription(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if r.Method == http.MethodGet {
		if !validStatusToken(token) {
			writeErr(w, http.StatusBadRequest, "invalid_token", "unsubscribe token is invalid", false)
			return
		}
		writeStatusTokenConfirmation(w, r, "Unsubscribe from status updates", "Unsubscribe", "unsubscribe", token)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "invalid unsubscribe request", false)
		return
	}
	token = r.FormValue("token")
	if !validStatusToken(token) || s.Store == nil {
		writeErr(w, http.StatusBadRequest, "invalid_token", "unsubscribe token is required", false)
		return
	}
	err := s.Store.UnsubscribeStatusSubscriber(r.Context(), r.PathValue("slug"), statusTokenHash(token))
	if err != nil {
		s.writeStatusLookupError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "Subscription removed.\n")
}

func writeStatusTokenConfirmation(w http.ResponseWriter, r *http.Request, title, actionLabel, actionPath, token string) {
	const page = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.Title}}</title><body><main><h1>{{.Title}}</h1>
<form method="post" action="/public/status/{{.Slug}}/{{.Action}}">
<input type="hidden" name="token" value="{{.Token}}"><button type="submit">{{.Label}}</button></form>
</main></body></html>`
	tmpl, err := template.New("status-token-confirmation").Parse(page)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "render_error", "failed to render confirmation", false)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if err := tmpl.Execute(w, map[string]string{
		"Title": title, "Slug": url.PathEscape(r.PathValue("slug")),
		"Action": actionPath, "Token": token, "Label": actionLabel,
	}); err != nil {
		http.Error(w, "failed to render confirmation", http.StatusInternalServerError)
	}
}

func (s *Server) statusProjection(r *http.Request) (store.PublicStatusProjection, error) {
	if s.Store == nil {
		return store.PublicStatusProjection{}, errors.New("status store unavailable")
	}
	return s.Store.PublicProjection(r.Context(), r.PathValue("slug"), time.Now().UTC())
}

func (s *Server) writeStatusLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "status page not found", false)
		return
	}
	s.Log.Error("status page request failed", "err", err)
	writeErr(w, http.StatusServiceUnavailable, "status_unavailable", "status page is temporarily unavailable", false)
}

func randomStatusToken() (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return hex.EncodeToString(token), nil
}

func statusTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validStatusToken(token string) bool {
	raw, err := hex.DecodeString(token)
	return err == nil && len(raw) == 32
}
