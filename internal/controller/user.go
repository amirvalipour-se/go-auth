package controller

import (
	"encoding/json"
	"net/http"

	"go-auth/internal/middleware"
	"go-auth/internal/service"
)

type UserController struct {
	user    *service.UserService
	session *service.SessionService
}

func NewUserController(user *service.UserService, session *service.SessionService) *UserController {
	return &UserController{user: user, session: session}
}

type registerRequest struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type loginRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type loginResponse struct {
	User      interface{}        `json:"user"`
	TokenPair *service.TokenPair `json:"tokens"`
}

func (c *UserController) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	user, err := c.user.Register(r.Context(), req.Name, req.Phone, req.Password)
	if err != nil {
		status := http.StatusConflict
		if err.Error() == "missing required fields" {
			status = http.StatusBadRequest
		}
		jsonError(w, err.Error(), status)
		return
	}

	jsonResponse(w, user, http.StatusCreated)
}

func (c *UserController) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	user, err := c.user.Login(r.Context(), req.Phone, req.Password)
	if err != nil {
		jsonError(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	tokens, err := c.session.Create(r.Context(), user.ID, r.RemoteAddr, r.UserAgent())
	if err != nil {
		jsonError(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	jsonResponse(w, loginResponse{User: user, TokenPair: tokens}, http.StatusOK)
}

func (c *UserController) GetMe(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	user, err := c.user.GetByID(r.Context(), uid)
	if err != nil {
		jsonError(w, "user not found", http.StatusNotFound)
		return
	}
	jsonResponse(w, user, http.StatusOK)
}
