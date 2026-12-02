package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/laststate/trace/internal/store"
)

var statusAdminSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,61}[a-z0-9])?$`)

type adminStatusComponent struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	Group          string          `json:"group"`
	Status         string          `json:"status"`
	ManualOverride *string         `json:"manual_override,omitempty"`
	Thresholds     json.RawMessage `json:"thresholds"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (s *Server) apiStatusAdmin(w http.ResponseWriter, r *http.Request) {
	project, ok := s.statusAdminProject(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		page, err := s.Store.StatusPageForProject(r.Context(), project.ID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "not_found", "status page is not configured", false)
				return
			}
			s.writeStatusAdminError(w, err)
			return
		}
		components, err := s.Store.ListStatusComponents(r.Context(), project.ID)
		if err != nil {
			s.writeStatusAdminError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"page": page, "components": adminStatusComponents(components)})
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
		var body struct {
			Slug    string `json:"slug"`
			Title   string `json:"title"`
			Enabled bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body", "invalid status page configuration", false)
			return
		}
		body.Slug = strings.TrimSpace(strings.ToLower(body.Slug))
		body.Title = strings.TrimSpace(body.Title)
		if !statusAdminSlugPattern.MatchString(body.Slug) || len(body.Title) < 1 || len(body.Title) > 120 {
			writeErr(w, http.StatusBadRequest, "invalid_configuration", "slug or title is invalid", false)
			return
		}
		page, err := s.Store.ConfigureStatusPage(r.Context(), project.ID, body.Slug, body.Title, body.Enabled)
		if err != nil {
			s.writeStatusAdminError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", false)
	}
}

func (s *Server) apiStatusComponents(w http.ResponseWriter, r *http.Request) {
	project, ok := s.statusAdminProject(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var body struct {
		Name       string         `json:"name"`
		Group      string         `json:"group"`
		Status     string         `json:"status"`
		Thresholds map[string]any `json:"thresholds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "invalid component configuration", false)
		return
	}
	if body.Status == "" {
		body.Status = "operational"
	}
	component, err := s.Store.UpsertStatusComponent(r.Context(), project.ID, body.Name, body.Group, body.Status, body.Thresholds)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "must contain") {
			writeErr(w, http.StatusBadRequest, "invalid_component", err.Error(), false)
			return
		}
		s.writeStatusAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, adminStatusComponents([]store.StatusComponent{component})[0])
}

func adminStatusComponents(components []store.StatusComponent) []adminStatusComponent {
	out := make([]adminStatusComponent, 0, len(components))
	for _, component := range components {
		out = append(out, adminStatusComponent{
			ID: component.ID, Name: component.Name, Group: component.Group, Status: component.Status,
			ManualOverride: component.ManualOverride, Thresholds: component.Thresholds,
			UpdatedAt: component.UpdatedAt,
		})
	}
	return out
}

func (s *Server) apiStatusComponent(w http.ResponseWriter, r *http.Request) {
	project, ok := s.statusAdminProject(w, r)
	if !ok {
		return
	}
	componentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", "invalid component id", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	var body struct {
		Status        string `json:"status"`
		ClearOverride bool   `json:"clear_override"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "invalid component status update", false)
		return
	}
	if body.ClearOverride {
		err = s.Store.ClearComponentOverride(r.Context(), project.ID, componentID)
	} else if body.Status != "" {
		err = s.Store.SetComponentStatus(r.Context(), project.ID, componentID, body.Status, true)
	} else {
		writeErr(w, http.StatusBadRequest, "invalid_status", "status or clear_override is required", false)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "component not found", false)
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "invalid component status") {
			writeErr(w, http.StatusBadRequest, "invalid_status", err.Error(), false)
			return
		}
		s.writeStatusAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) apiStatusIncidents(w http.ResponseWriter, r *http.Request) {
	project, ok := s.statusAdminProject(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var body struct {
		IncidentID  string `json:"incident_id"`
		ComponentID string `json:"component_id"`
		Severity    string `json:"severity"`
		Title       string `json:"title"`
		Status      string `json:"status"`
		Message     string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "invalid incident request", false)
		return
	}
	var componentID *uuid.UUID
	if body.ComponentID != "" {
		id, err := uuid.Parse(body.ComponentID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_component_id", "invalid component id", false)
			return
		}
		componentID = &id
	}
	if body.IncidentID != "" {
		id, err := uuid.Parse(body.IncidentID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_incident_id", "invalid incident id", false)
			return
		}
		updateID, err := s.Store.AddStatusIncidentUpdate(r.Context(), project.ID, id, body.Status, body.Message)
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "incident not found", false)
			return
		}
		if err != nil {
			if strings.Contains(err.Error(), "invalid incident") || strings.Contains(err.Error(), "message must") {
				writeErr(w, http.StatusBadRequest, "invalid_update", err.Error(), false)
				return
			}
			s.writeStatusAdminError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"incident_id": id.String(), "update_id": updateID.String()})
		return
	}
	incidentID, updateID, created, err := s.Store.OpenStatusIncident(
		r.Context(), project.ID, componentID, "", body.Severity, body.Title, body.Message,
	)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "component not found", false)
			return
		}
		if strings.Contains(err.Error(), "invalid incident") || strings.Contains(err.Error(), "required") {
			writeErr(w, http.StatusBadRequest, "invalid_incident", err.Error(), false)
			return
		}
		s.writeStatusAdminError(w, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]string{"incident_id": incidentID.String(), "update_id": updateID.String()})
}

func (s *Server) statusAdminProject(w http.ResponseWriter, r *http.Request) (store.Project, bool) {
	if s.Store == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable", "status store is unavailable", true)
		return store.Project{}, false
	}
	project, err := s.project(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "project not found", false)
		return store.Project{}, false
	}
	if err := s.checkOrgMatch(r, project.OrganizationID); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "project not found", false)
		return store.Project{}, false
	}
	return project, true
}

func (s *Server) requireStatusAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := sessionFrom(s, r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "login required", false)
			return
		}
		if !s.userHasRole(sess, "admin") {
			writeErr(w, http.StatusForbidden, "forbidden", "admin role required", false)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessKey, sess)))
	}
}

func (s *Server) writeStatusAdminError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		writeErr(w, http.StatusConflict, "conflict", "status page slug or component already exists", false)
		return
	}
	s.Log.Error("status page administration failed", "err", err)
	writeErr(w, http.StatusInternalServerError, "status_admin_error", "status page update failed", true)
}
