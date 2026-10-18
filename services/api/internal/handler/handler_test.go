package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tokane888/router-manager-go/services/api/internal/usecase"
)

type mockDomainBlocker struct {
	gotDomain string
	err       error
}

func (m *mockDomainBlocker) BlockDomain(_ context.Context, domain string) (string, error) {
	m.gotDomain = domain
	if m.err != nil {
		return "", m.err
	}
	return domain, nil
}

type mockSSHReservation struct {
	err error
}

func (m *mockSSHReservation) Reserve() error {
	return m.err
}

func TestNew(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		target         string
		blockerErr     error
		reservationErr error
		wantStatus     int
		wantMessage    string
		wantDomain     string
	}{
		{
			name:        "ドメインブロック成功",
			method:      http.MethodPut,
			target:      "/v1/block/domain/example.com",
			wantStatus:  http.StatusOK,
			wantMessage: "example.com is added to block list.",
			wantDomain:  "example.com",
		},
		{
			name:        "旧APIのip_blockパラメータは無視",
			method:      http.MethodPut,
			target:      "/v1/block/domain/example.com?ip_block=true",
			wantStatus:  http.StatusOK,
			wantMessage: "example.com is added to block list.",
			wantDomain:  "example.com",
		},
		{
			name:        "不正なドメインは400",
			method:      http.MethodPut,
			target:      "/v1/block/domain/bad_domain-",
			blockerErr:  fmt.Errorf("%w: %q", usecase.ErrInvalidDomain, "bad_domain-"),
			wantStatus:  http.StatusBadRequest,
			wantMessage: `invalid domain: "bad_domain-"`,
			wantDomain:  "bad_domain-",
		},
		{
			name:        "ドメインブロック失敗は500",
			method:      http.MethodPut,
			target:      "/v1/block/domain/example.com",
			blockerErr:  errors.New("restart error"),
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "failed to block domain",
			wantDomain:  "example.com",
		},
		{
			name:       "メソッド違いは405",
			method:     http.MethodGet,
			target:     "/v1/block/domain/example.com",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:        "SSH起動予約成功",
			method:      http.MethodPost,
			target:      "/v1/ssh/boot_reservation",
			wantStatus:  http.StatusOK,
			wantMessage: "SSH boot reservation file created.",
		},
		{
			name:           "予約不可の曜日は403",
			method:         http.MethodPost,
			target:         "/v1/ssh/boot_reservation",
			reservationErr: usecase.ErrReservationNotAllowed,
			wantStatus:     http.StatusForbidden,
			wantMessage:    usecase.ErrReservationNotAllowed.Error(),
		},
		{
			name:           "SSH起動予約失敗は500",
			method:         http.MethodPost,
			target:         "/v1/ssh/boot_reservation",
			reservationErr: errors.New("permission denied"),
			wantStatus:     http.StatusInternalServerError,
			wantMessage:    "failed to create ssh boot reservation",
		},
		{
			name:       "削除済みの/pingは404",
			method:     http.MethodGet,
			target:     "/ping",
			wantStatus: http.StatusNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocker := &mockDomainBlocker{err: tt.blockerErr}
			reservation := &mockSSHReservation{err: tt.reservationErr}
			h := New(blocker, reservation, slog.New(slog.NewTextHandler(io.Discard, nil)))

			req := httptest.NewRequestWithContext(context.Background(), tt.method, tt.target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if blocker.gotDomain != tt.wantDomain {
				t.Errorf("domain = %q, want %q", blocker.gotDomain, tt.wantDomain)
			}
			if tt.wantMessage == "" {
				return
			}
			var body messageResponse
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("failed to decode body: %v", err)
			}
			if body.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, tt.wantMessage)
			}
		})
	}
}
