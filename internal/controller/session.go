package controller

import (
	"encoding/json"
	"net/http"

	"go-auth/internal/middleware"
	"go-auth/internal/service"

	"github.com/go-chi/chi/v5"
)

type SessionController struct {
	session *service.SessionService
}

func NewSessionController(session *service.SessionService) *SessionController {
	return &SessionController{session: session}
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (c *SessionController) Refresh(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	sid := middleware.GetSID(r.Context())

	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	tokens, err := c.session.Refresh(r.Context(), sid, uid, req.RefreshToken, r.RemoteAddr, r.UserAgent())
	if err != nil {
		jsonError(w, err.Error(), http.StatusUnauthorized)
		return
	}

	jsonResponse(w, tokens, http.StatusOK)
}

func (c *SessionController) Logout(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	sid := middleware.GetSID(r.Context())

	if err := c.session.Revoke(r.Context(), uid, sid); err != nil {
		jsonError(w, "failed to logout", http.StatusInternalServerError)
		return
	}

	jsonResponse(w, map[string]string{"message": "logged out"}, http.StatusOK)
}

func (c *SessionController) LogoutAll(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())

	if err := c.session.RevokeAll(r.Context(), uid); err != nil {
		jsonError(w, "failed to logout all", http.StatusInternalServerError)
		return
	}

	jsonResponse(w, map[string]string{"message": "all sessions revoked"}, http.StatusOK)
}

func (c *SessionController) List(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())

	sessions, err := c.session.List(r.Context(), uid)
	if err != nil {
		jsonError(w, "failed to list sessions", http.StatusInternalServerError)
		return
	}

	jsonResponse(w, sessions, http.StatusOK)
}

func (c *SessionController) Delete(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	sid := chi.URLParam(r, "id")

	if err := c.session.Delete(r.Context(), uid, sid); err != nil {
		jsonError(w, "failed to delete session", http.StatusInternalServerError)
		return
	}

	jsonResponse(w, map[string]string{"message": "session deleted"}, http.StatusOK)
}

func jsonResponse(w http.ResponseWriter, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	jsonResponse(w, map[string]string{"error": msg}, status)
}
