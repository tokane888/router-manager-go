package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/tokane888/router-manager-go/services/api/internal/usecase"
)

// DomainBlocker ドメインの名前解決ブロックを行う
type DomainBlocker interface {
	BlockDomain(ctx context.Context, domain string) (string, error)
}

// SSHReservation SSHサーバー起動予約を行う
type SSHReservation interface {
	Reserve() error
}

type handler struct {
	blocker     DomainBlocker
	reservation SSHReservation
	logger      *slog.Logger
}

type messageResponse struct {
	Message string `json:"message"`
}

// New APIのルーティングを設定したhttp.Handlerを返す
func New(blocker DomainBlocker, reservation SSHReservation, logger *slog.Logger) http.Handler {
	h := &handler{
		blocker:     blocker,
		reservation: reservation,
		logger:      logger,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v1/block/domain/{domain}", h.blockDomain)
	mux.HandleFunc("POST /v1/ssh/boot_reservation", h.sshBootReservation)
	return mux
}

func (h *handler) blockDomain(w http.ResponseWriter, r *http.Request) {
	domain := r.PathValue("domain")
	h.logger.Info("block domain requested", slog.String("domain", domain))

	// クライアント切断時にdnsmasqの再起動が中断されないようcancelを切り離す
	ctx := context.WithoutCancel(r.Context())
	d, err := h.blocker.BlockDomain(ctx, domain)
	if errors.Is(err, usecase.ErrInvalidDomain) {
		h.writeJSON(w, http.StatusBadRequest, messageResponse{Message: err.Error()})
		return
	}
	if err != nil {
		h.logger.Error("failed to block domain", slog.String("domain", domain), slog.Any("error", err))
		h.writeJSON(w, http.StatusInternalServerError, messageResponse{Message: "failed to block domain"})
		return
	}
	h.writeJSON(w, http.StatusOK, messageResponse{Message: d + " is added to block list."})
}

func (h *handler) sshBootReservation(w http.ResponseWriter, _ *http.Request) {
	h.logger.Info("ssh boot reservation requested")

	err := h.reservation.Reserve()
	if errors.Is(err, usecase.ErrReservationNotAllowed) {
		h.writeJSON(w, http.StatusForbidden, messageResponse{Message: err.Error()})
		return
	}
	if err != nil {
		h.logger.Error("failed to reserve ssh boot", slog.Any("error", err))
		h.writeJSON(w, http.StatusInternalServerError, messageResponse{Message: "failed to create ssh boot reservation"})
		return
	}
	h.writeJSON(w, http.StatusOK, messageResponse{Message: "SSH boot reservation file created."})
}

func (h *handler) writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.logger.Warn("failed to write response", slog.Any("error", err))
	}
}
