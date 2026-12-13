package handler

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"auth_service/internal/domain/user"
	"auth_service/internal/transport/http/dto"
)

type Handler struct {
	svc                  user.Service
	adminRegistrationKey string
}

func New(svc user.Service, adminRegistrationKey string) *Handler {
	return &Handler{svc: svc, adminRegistrationKey: adminRegistrationKey}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email, err := user.NewEmail(req.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid email")
		return
	}
	// no name given - use the part of the email before @
	rawName := req.Name
	if strings.TrimSpace(rawName) == "" {
		rawName, _, _ = strings.Cut(email.String(), "@")
	}
	name, err := user.NewName(rawName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid name")
		return
	}

	role, err := user.ParseRole(req.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if role == user.RoleAdmin && !h.canRegisterAdmin(r.Header.Get("X-Admin-Registration-Key")) {
		writeError(w, http.StatusForbidden, "admin registration requires the provisioning key")
		return
	}
	if err := h.svc.Register(r.Context(), name, email, req.Password, role); err != nil {
		switch {
		case errors.Is(err, user.ErrEmailAlreadyExists):
			writeError(w, http.StatusConflict, "email already registered")
		case errors.Is(err, user.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "could not register user")
		}
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"message": "user registered", "role": string(role)})
}

func (h *Handler) canRegisterAdmin(provided string) bool {
	if len(h.adminRegistrationKey) < 32 {
		return false
	}
	want, got := sha256.Sum256([]byte(h.adminRegistrationKey)), sha256.Sum256([]byte(provided))
	return subtle.ConstantTimeCompare(want[:], got[:]) == 1
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email, err := user.NewEmail(req.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid email")
		return
	}

	id, token, err := h.svc.Login(r.Context(), email, req.Password)
	if err != nil {
		if errors.Is(err, user.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not login")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, dto.AuthResponse{ID: id, Token: token})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	id, err := user.NewUserID(r.Header.Get("X-User-Id"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	u, err := h.svc.Profile(r.Context(), id)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load user")
		return
	}

	writeJSON(w, http.StatusOK, dto.UserResponse{
		ID:        u.ID().String(),
		Name:      u.Name().String(),
		Email:     u.Email().String(),
		CreatedAt: u.CreatedAt(),
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, dto.ErrorResponse{Error: message})
}
