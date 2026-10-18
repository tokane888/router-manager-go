package usecase

import (
	"errors"
	"fmt"
	"time"
)

// ErrReservationNotAllowed 予約可能な曜日ではない
var ErrReservationNotAllowed = errors.New("ssh boot reservation is only allowed on Friday")

// 予約可能な曜日
var allowedReservationDays = map[time.Weekday]bool{
	time.Friday: true,
}

// SSHReservationConfig SSHサーバー起動予約の設定
type SSHReservationConfig struct {
	// Location 曜日判定に使用するタイムゾーン
	Location *time.Location
}

// ReservationStore 予約を保存する
type ReservationStore interface {
	Create() error
}

// SSHReservation SSHサーバー起動予約を行う
type SSHReservation struct {
	store    ReservationStore
	location *time.Location
	now      func() time.Time
}

// NewSSHReservation creates a new SSHReservation
func NewSSHReservation(cfg SSHReservationConfig, store ReservationStore) *SSHReservation {
	return &SSHReservation{
		store:    store,
		location: cfg.Location,
		now:      time.Now,
	}
}

// Reserve 予約可能な曜日の場合、SSHサーバー起動予約を行う
func (u *SSHReservation) Reserve() error {
	if !allowedReservationDays[u.now().In(u.location).Weekday()] {
		return ErrReservationNotAllowed
	}
	if err := u.store.Create(); err != nil {
		return fmt.Errorf("failed to create ssh boot reservation: %w", err)
	}
	return nil
}
