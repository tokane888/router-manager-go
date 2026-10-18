package config

import (
	"os"
	"testing"
	"time"

	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/dnsmasq"
	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/reservation"
)

func validTestConfig() *Config {
	return &Config{
		Env:  "prod",
		Port: 8000,
		Dnsmasq: dnsmasq.Config{
			BlocklistFile:  "/etc/router-manager/dnsmasq.blocklist.conf",
			InitScript:     "/etc/init.d/dnsmasq",
			RestartTimeout: 30 * time.Second,
		},
		Reservation: reservation.Config{
			FilePath: "/var/lib/router-manager/ssh_boot_reservation",
		},
	}
}

func Test_validateConfig(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*Config)
		wantErr bool
	}{
		{name: "正常", modify: func(*Config) {}},
		{name: "不正なENV", modify: func(c *Config) { c.Env = "production" }, wantErr: true},
		{name: "ポートが0", modify: func(c *Config) { c.Port = 0 }, wantErr: true},
		{name: "ポートが範囲外", modify: func(c *Config) { c.Port = 65536 }, wantErr: true},
		{name: "ブロックリストファイルが空", modify: func(c *Config) { c.Dnsmasq.BlocklistFile = "" }, wantErr: true},
		{name: "initスクリプトが空", modify: func(c *Config) { c.Dnsmasq.InitScript = "" }, wantErr: true},
		{name: "再起動タイムアウトが0", modify: func(c *Config) { c.Dnsmasq.RestartTimeout = 0 }, wantErr: true},
		{name: "予約ファイルが空", modify: func(c *Config) { c.Reservation.FilePath = "" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validTestConfig()
			tt.modify(cfg)
			err := validateConfig(cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(*testing.T, *Config)
	}{
		{
			name: "環境変数未設定時はデフォルト値",
			env:  map[string]string{},
			check: func(t *testing.T, c *Config) {
				if c.Env != "local" || c.Port != 8000 || !c.Dnsmasq.DryRun {
					t.Errorf("unexpected defaults: %+v", c)
				}
				if c.SSHReservation.Location.String() != "Asia/Tokyo" {
					t.Errorf("location = %s, want Asia/Tokyo", c.SSHReservation.Location)
				}
			},
		},
		{
			name: "環境変数で上書き",
			env: map[string]string{
				"ENV":                    "prod",
				"API_PORT":               "18000",
				"DNSMASQ_DRY_RUN":        "false",
				"DNSMASQ_BLOCKLIST_FILE": "/tmp/blocklist.conf",
				"TIMEZONE":               "UTC",
			},
			check: func(t *testing.T, c *Config) {
				if c.Env != "prod" || c.Port != 18000 || c.Dnsmasq.DryRun || c.Dnsmasq.BlocklistFile != "/tmp/blocklist.conf" {
					t.Errorf("unexpected config: %+v", c)
				}
				if c.SSHReservation.Location != time.UTC {
					t.Errorf("location = %s, want UTC", c.SSHReservation.Location)
				}
			},
		},
		{name: "API_PORTが数値でない", env: map[string]string{"API_PORT": "abc"}, wantErr: true},
		{name: "DNSMASQ_DRY_RUNがboolでない", env: map[string]string{"DNSMASQ_DRY_RUN": "yes"}, wantErr: true},
		{name: "DNSMASQ_RESTART_TIMEOUTがdurationでない", env: map[string]string{"DNSMASQ_RESTART_TIMEOUT": "30"}, wantErr: true},
		{name: "不正なTIMEZONE", env: map[string]string{"TIMEZONE": "Invalid/Zone"}, wantErr: true},
		{name: "不正なENV", env: map[string]string{"ENV": "production"}, wantErr: true},
	}
	keys := []string{
		"ENV", "API_PORT", "LOG_LEVEL", "LOG_FORMAT", "DNSMASQ_BLOCKLIST_FILE", "DNSMASQ_INIT_SCRIPT",
		"DNSMASQ_DRY_RUN", "DNSMASQ_RESTART_TIMEOUT", "SSH_BOOT_RESERVATION_FILE", "TIMEZONE",
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range keys {
				// t.Setenvで元の値を復元させた上で未設定状態にする
				t.Setenv(k, "")
				os.Unsetenv(k)
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			cfg, err := NewConfig("test")
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, cfg)
			}
		})
	}
}
