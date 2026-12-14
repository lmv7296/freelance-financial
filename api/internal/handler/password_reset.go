package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"go-freelancer/internal/repository"
	"go-freelancer/internal/service"
)

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// forgotPasswordMessage is the one answer to every forgot-password request.
const forgotPasswordMessage = "if an account exists for this email address, we have sent a link to set a new password"

// ForgotPassword handles POST /api/v1/auth/forgot-password.
// The answer is always the same and comes right away: the work, including
// sending the email, happens in the background, so neither the response nor
// its timing tells whether the address has an account.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		h.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		h.WriteError(w, http.StatusBadRequest, "email is required")
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	go func() {
		defer cancel()
		if err := h.authSvc.RequestPasswordReset(ctx, req.Email); err != nil && !errors.Is(err, service.ErrEmailInvalid) {
			h.logger.Error("failed to handle password reset request", "err", err)
		}
	}()

	_ = h.WriteJSON(w, http.StatusOK, messageResponse{Message: forgotPasswordMessage})
}

// ResetPassword handles POST /api/v1/auth/reset-password: sets a new password
// with the token from the link in the email.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		h.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := h.authSvc.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		switch {
		case errors.Is(err, service.ErrPasswordTooWeak):
			h.WriteError(w, http.StatusUnprocessableEntity, "password must be between 8 and 72 characters long")
		case errors.Is(err, repository.ErrResetTokenInvalid):
			h.WriteError(w, http.StatusBadRequest, "this link is invalid or expired; request a new one")
		default:
			h.logger.Error("failed to reset password", "err", err)
			h.WriteError(w, http.StatusInternalServerError, "failed to reset password")
		}
		return
	}

	_ = h.WriteJSON(w, http.StatusOK, messageResponse{Message: "password updated; log in with your new password"})
}
