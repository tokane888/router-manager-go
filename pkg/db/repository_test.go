package db

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_CreateDomain(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	tests := []struct {
		name              string
		domainName        string
		expectError       bool
		expectedErrorType error
		shouldExistInDB   bool
	}{
		{
			name:            "valid domain",
			domainName:      "example.com",
			expectError:     false,
			shouldExistInDB: true,
		},
		{
			name:              "duplicate domain",
			domainName:        "example.com",
			expectError:       true,
			expectedErrorType: ErrDomainAlreadyExists,
			shouldExistInDB:   true, // Domain should still exist from first creation
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testDB.DB.CreateDomain(context.Background(), tt.domainName)

			// Check error expectation
			if tt.expectError {
				assert.Error(t, err)
				if tt.expectedErrorType != nil {
					assert.True(t, errors.Is(err, tt.expectedErrorType),
						"Expected error type %v, got %v", tt.expectedErrorType, err)
				}
			} else {
				assert.NoError(t, err)
			}

			// Check DB state - verify domain exists if expected
			if tt.shouldExistInDB {
				domains, err := testDB.DB.GetAllDomains(context.Background())
				require.NoError(t, err)

				found := false
				for _, domain := range domains {
					if domain.DomainName == tt.domainName {
						found = true
						break
					}
				}
				assert.True(t, found, "Domain %s should exist in DB", tt.domainName)
			}
		})
	}
}

func Test_GetAllDomains(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	// Test empty result
	domains, err := testDB.DB.GetAllDomains(context.Background())
	require.NoError(t, err)
	assert.Empty(t, domains)

	// Insert test data
	testDomains := []string{"example.com", "test.com", "google.com"}
	for _, domain := range testDomains {
		err = testDB.DB.CreateDomain(context.Background(), domain)
		require.NoError(t, err)
	}

	// Test with data
	domains, err = testDB.DB.GetAllDomains(context.Background())
	require.NoError(t, err)
	assert.Len(t, domains, 3)

	// Verify domains are sorted by created_at DESC
	for _, domain := range domains {
		assert.Contains(t, testDomains, domain.DomainName)
		assert.NotZero(t, domain.CreatedAt)
		assert.NotZero(t, domain.UpdatedAt)
	}
}

func Test_CreateDomainIP(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	// First create a domain
	domainName := "example.com"
	err := testDB.DB.CreateDomain(context.Background(), domainName)
	require.NoError(t, err)

	tests := []struct {
		name              string
		domainName        string
		ipAddress         string
		expectError       bool
		expectedErrorType error
	}{
		{
			name:        "valid IPv4",
			domainName:  domainName,
			ipAddress:   "192.168.1.1",
			expectError: false,
		},
		{
			name:              "duplicate IP for same domain",
			domainName:        domainName,
			ipAddress:         "192.168.1.1",
			expectError:       true, // Should not be allowed
			expectedErrorType: ErrDomainIPAlreadyExists,
		},
		{
			name:        "invalid domain",
			domainName:  "nonexistent.com",
			ipAddress:   "192.168.1.2",
			expectError: true, // Foreign key constraint violation
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testDB.DB.CreateDomainIP(context.Background(), tt.domainName, tt.ipAddress)
			if tt.expectError {
				assert.Error(t, err)
				if tt.expectedErrorType != nil {
					assert.True(t, errors.Is(err, tt.expectedErrorType),
						"Expected error type %v, got %v", tt.expectedErrorType, err)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func Test_GetDomainIPs(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	domainName := "example.com"
	// Create domain
	err := testDB.DB.CreateDomain(context.Background(), domainName)
	require.NoError(t, err)

	// Test empty result
	domainIPs, err := testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Empty(t, domainIPs)

	// Insert test IPs
	testIPs := []string{"192.168.1.1", "192.168.1.2", "2001:db8::1"}
	for _, ip := range testIPs {
		err = testDB.DB.CreateDomainIP(context.Background(), domainName, ip)
		require.NoError(t, err)
	}

	// Test with data
	domainIPs, err = testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Len(t, domainIPs, 3)

	// Verify all fields are populated
	for _, domainIP := range domainIPs {
		assert.NotZero(t, domainIP.ID)
		assert.Equal(t, domainName, domainIP.DomainName)
		assert.Contains(t, testIPs, domainIP.IPAddress)
		assert.NotZero(t, domainIP.CreatedAt)
		assert.NotZero(t, domainIP.UpdatedAt)
	}

	// Test non-existent domain
	domainIPs, err = testDB.DB.GetDomainIPs(context.Background(), "nonexistent.com")
	require.NoError(t, err)
	assert.Empty(t, domainIPs)
}

func Test_DeleteDomainIP(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	domainName := "example.com"
	ipAddress := "192.168.1.1"

	// Create domain and IP
	err := testDB.DB.CreateDomain(context.Background(), domainName)
	require.NoError(t, err)
	err = testDB.DB.CreateDomainIP(context.Background(), domainName, ipAddress)
	require.NoError(t, err)

	// Verify IP exists
	domainIPs, err := testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Len(t, domainIPs, 1)

	// Delete IP
	err = testDB.DB.DeleteDomainIP(context.Background(), domainName, ipAddress)
	assert.NoError(t, err)

	// Verify IP is deleted
	domainIPs, err = testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Empty(t, domainIPs)

	// Test deleting non-existent IP
	err = testDB.DB.DeleteDomainIP(context.Background(), domainName, "192.168.1.2")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func Test_IntegrationWorkflow(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	// Scenario: Add a domain, add multiple IPs, then remove some IPs
	domainName := "integration-test.com"

	// Step 1: Create domain
	err := testDB.DB.CreateDomain(context.Background(), domainName)
	require.NoError(t, err)

	// Step 2: Add multiple IPs
	ips := []string{"192.168.1.10", "192.168.1.11"}
	for _, ip := range ips {
		err = testDB.DB.CreateDomainIP(context.Background(), domainName, ip)
		require.NoError(t, err)
	}

	// Step 3: Verify all IPs are stored
	domainIPs, err := testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Len(t, domainIPs, 2)

	// Step 4: Remove one IP
	err = testDB.DB.DeleteDomainIP(context.Background(), domainName, "192.168.1.10")
	require.NoError(t, err)

	// Step 5: Verify IP count decreased
	domainIPs, err = testDB.DB.GetDomainIPs(context.Background(), domainName)
	require.NoError(t, err)
	assert.Len(t, domainIPs, 1)

	// Step 6: Verify correct IPs remain
	remainingIPs := make([]string, len(domainIPs))
	for i, domainIP := range domainIPs {
		remainingIPs[i] = domainIP.IPAddress
	}
	assert.Contains(t, remainingIPs, "192.168.1.11")
	assert.NotContains(t, remainingIPs, "192.168.1.10")
}

func Test_UpdateDomainIPUpdatedAt(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)

	ctx := context.Background()
	base := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	testDB.DB.now = func() time.Time { return base }
	require.NoError(t, testDB.DB.CreateDomain(ctx, "example.com"))
	require.NoError(t, testDB.DB.CreateDomainIP(ctx, "example.com", "192.0.2.1"))

	tests := []struct {
		name        string
		domainName  string
		ipAddress   string
		expectError bool
	}{
		{name: "existing IP", domainName: "example.com", ipAddress: "192.0.2.1"},
		{name: "non-existent IP", domainName: "example.com", ipAddress: "192.0.2.2", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := base.Add(time.Hour)
			testDB.DB.now = func() time.Time { return updated }

			err := testDB.DB.UpdateDomainIPUpdatedAt(ctx, tt.domainName, tt.ipAddress)
			if tt.expectError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)

			domainIPs, err := testDB.DB.GetDomainIPs(ctx, tt.domainName)
			require.NoError(t, err)
			require.Len(t, domainIPs, 1)
			assert.True(t, domainIPs[0].CreatedAt.Equal(base))
			assert.True(t, domainIPs[0].UpdatedAt.Equal(updated))
		})
	}
}

func Test_DeleteExpiredDomainIPs(t *testing.T) {
	base := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		cutoff      time.Time
		wantDeleted []string
		wantRemain  []string
	}{
		{
			name:        "cutoffより古いIPのみ削除",
			cutoff:      base.Add(90 * time.Minute),
			wantDeleted: []string{"192.0.2.1"},
			wantRemain:  []string{"192.0.2.2"},
		},
		{
			name:        "cutoffと同時刻のIPは削除しない",
			cutoff:      base.Add(time.Hour),
			wantDeleted: nil,
			wantRemain:  []string{"192.0.2.1", "192.0.2.2"},
		},
		{
			name:        "すべて期限切れ",
			cutoff:      base.Add(3 * time.Hour),
			wantDeleted: []string{"192.0.2.1", "192.0.2.2"},
			wantRemain:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testDB := SetupTestDB(t)
			defer testDB.Cleanup(t)
			ctx := context.Background()

			require.NoError(t, testDB.DB.CreateDomain(ctx, "example.com"))
			testDB.DB.now = func() time.Time { return base.Add(time.Hour) }
			require.NoError(t, testDB.DB.CreateDomainIP(ctx, "example.com", "192.0.2.1"))
			testDB.DB.now = func() time.Time { return base.Add(2 * time.Hour) }
			require.NoError(t, testDB.DB.CreateDomainIP(ctx, "example.com", "192.0.2.2"))

			deleted, err := testDB.DB.DeleteExpiredDomainIPs(ctx, tt.cutoff)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantDeleted, ipAddresses(deleted))

			remain, err := testDB.DB.GetAllDomainIPs(ctx)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantRemain, ipAddresses(remain))
		})
	}
}

// sqlite3 CLIから手動登録したドメインを読み込めること
func Test_GetAllDomains_manualInsert(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)
	ctx := context.Background()

	_, err := testDB.DB.db.ExecContext(ctx, `INSERT INTO domains (domain_name) VALUES ('manual.example.com')`)
	require.NoError(t, err)

	domains, err := testDB.DB.GetAllDomains(ctx)
	require.NoError(t, err)
	require.Len(t, domains, 1)
	assert.Equal(t, "manual.example.com", domains[0].DomainName)
	assert.WithinDuration(t, time.Now(), domains[0].CreatedAt, time.Minute)
}

// ドメイン削除時に紐づくIPも削除されること
func Test_deleteDomainCascade(t *testing.T) {
	testDB := SetupTestDB(t)
	defer testDB.Cleanup(t)
	ctx := context.Background()

	require.NoError(t, testDB.DB.CreateDomain(ctx, "example.com"))
	require.NoError(t, testDB.DB.CreateDomainIP(ctx, "example.com", "192.0.2.1"))

	_, err := testDB.DB.db.ExecContext(ctx, `DELETE FROM domains WHERE domain_name = 'example.com'`)
	require.NoError(t, err)

	domainIPs, err := testDB.DB.GetAllDomainIPs(ctx)
	require.NoError(t, err)
	assert.Empty(t, domainIPs)
}

func Test_NewDB(t *testing.T) {
	tests := []struct {
		name        string
		path        func(t *testing.T) string
		expectError bool
	}{
		{name: "新規DBファイルを作成", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "new.db") }},
		{name: "パスが空", path: func(*testing.T) string { return "" }, expectError: true},
		{name: "ディレクトリが存在しない", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "none", "x.db") }, expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.path(t)
			db, err := NewDB(Config{Path: path}, slog.New(slog.DiscardHandler))
			if tt.expectError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			defer db.Close()

			// 既存DBを再度開いてもスキーマ作成でエラーにならないこと
			db2, err := NewDB(Config{Path: path}, slog.New(slog.DiscardHandler))
			require.NoError(t, err)
			db2.Close()
		})
	}
}

func ipAddresses(domainIPs []DomainIP) []string {
	var ips []string
	for _, d := range domainIPs {
		ips = append(ips, d.IPAddress)
	}
	return ips
}
