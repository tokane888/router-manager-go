package usecase

import (
	"errors"
	"testing"
	"time"
)

type mockReservationStore struct {
	created int
	err     error
}

func (m *mockReservationStore) Create() error {
	m.created++
	return m.err
}

func TestSSHReservation_Reserve(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	tests := []struct {
		name        string
		now         time.Time
		store       *mockReservationStore
		wantErr     error
		wantAnyErr  bool
		wantCreated int
	}{
		{
			name:        "金曜日は予約可能",
			now:         time.Date(2026, 10, 16, 12, 0, 0, 0, jst),
			store:       &mockReservationStore{},
			wantCreated: 1,
		},
		{
			name:        "木曜日は予約不可",
			now:         time.Date(2026, 10, 15, 12, 0, 0, 0, jst),
			store:       &mockReservationStore{},
			wantErr:     ErrReservationNotAllowed,
			wantCreated: 0,
		},
		{
			// UTCでは木曜日だが、JSTでは金曜日
			name:        "曜日判定は設定したタイムゾーンで行う",
			now:         time.Date(2026, 10, 15, 20, 0, 0, 0, time.UTC),
			store:       &mockReservationStore{},
			wantCreated: 1,
		},
		{
			// UTCでは金曜日だが、JSTでは土曜日
			name:        "JSTで土曜日になる場合は予約不可",
			now:         time.Date(2026, 10, 16, 16, 0, 0, 0, time.UTC),
			store:       &mockReservationStore{},
			wantErr:     ErrReservationNotAllowed,
			wantCreated: 0,
		},
		{
			name:        "予約ファイル作成失敗",
			now:         time.Date(2026, 10, 16, 12, 0, 0, 0, jst),
			store:       &mockReservationStore{err: errors.New("permission denied")},
			wantAnyErr:  true,
			wantCreated: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := NewSSHReservation(SSHReservationConfig{Location: jst}, tt.store)
			u.now = func() time.Time { return tt.now }
			err := u.Reserve()
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got: %v", tt.wantErr, err)
				}
			case tt.wantAnyErr:
				if err == nil {
					t.Fatal("expected error, got nil")
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
			if tt.store.created != tt.wantCreated {
				t.Errorf("store.Create called %d times, want %d", tt.store.created, tt.wantCreated)
			}
		})
	}
}
