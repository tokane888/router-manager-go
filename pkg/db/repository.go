package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// isUniqueViolation SQLiteの一意制約(主キー含む)違反か判定する
func isUniqueViolation(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

// Domain repository operations

// CreateDomain inserts a new domain into the database
func (db *DB) CreateDomain(ctx context.Context, domainName string) error {
	query := `INSERT INTO domains (domain_name, created_at, updated_at) VALUES (?, ?, ?)`
	now := db.currentTime()
	_, err := db.db.ExecContext(ctx, query, domainName, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			db.log.Warn("Domain already exists", slog.String("domain", domainName))
			return fmt.Errorf("failed to create domain %s: %w", domainName, ErrDomainAlreadyExists)
		}

		db.log.Error("Failed to create domain", slog.String("domain", domainName), slog.Any("error", err))
		return fmt.Errorf("failed to create domain %s: %w", domainName, err)
	}

	db.log.Info("Domain created successfully", slog.String("domain", domainName))
	return nil
}

// GetAllDomains retrieves all domains
func (db *DB) GetAllDomains(ctx context.Context) ([]Domain, error) {
	query := `SELECT domain_name, created_at, updated_at FROM domains ORDER BY domain_name`

	rows, err := db.db.QueryContext(ctx, query)
	if err != nil {
		db.log.Error("Failed to get all domains", slog.Any("error", err))
		return nil, fmt.Errorf("failed to get all domains: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var domains []Domain
	for rows.Next() {
		domain, err := scanDomain(rows)
		if err != nil {
			db.log.Error("Failed to scan domain row", slog.Any("error", err))
			return nil, fmt.Errorf("failed to scan domain row: %w", err)
		}
		domains = append(domains, domain)
	}

	if err := rows.Err(); err != nil {
		db.log.Error("Failed to iterate domain rows", slog.Any("error", err))
		return nil, fmt.Errorf("failed to iterate domain rows: %w", err)
	}

	return domains, nil
}

// Domain IP repository operations

// CreateDomainIP inserts a new IP address for a domain
func (db *DB) CreateDomainIP(ctx context.Context, domainName, ipAddress string) error {
	query := `INSERT INTO domain_ips (domain_name, ip_address, created_at, updated_at) VALUES (?, ?, ?, ?)`
	now := db.currentTime()
	_, err := db.db.ExecContext(ctx, query, domainName, ipAddress, now, now)
	if err != nil {
		// ユニークキー制約に抵触している場合domain, ipペアが登録済み
		if isUniqueViolation(err) {
			db.log.Warn("Domain IP already exists",
				slog.String("domain", domainName),
				slog.String("ip", ipAddress))
			return fmt.Errorf("failed to create domain IP %s for %s: %w", ipAddress, domainName, ErrDomainIPAlreadyExists)
		}

		db.log.Error("Failed to create domain IP",
			slog.String("domain", domainName),
			slog.String("ip", ipAddress),
			slog.Any("error", err))
		return fmt.Errorf("failed to create domain IP %s for %s: %w", ipAddress, domainName, err)
	}

	db.log.Info("Domain IP created successfully",
		slog.String("domain", domainName),
		slog.String("ip", ipAddress))
	return nil
}

// GetDomainIPs retrieves all IP addresses for a domain
func (db *DB) GetDomainIPs(ctx context.Context, domainName string) ([]DomainIP, error) {
	query := `SELECT id, domain_name, ip_address, created_at, updated_at
			  FROM domain_ips WHERE domain_name = ? ORDER BY domain_name`

	rows, err := db.db.QueryContext(ctx, query, domainName)
	if err != nil {
		db.log.Error("Failed to get domain IPs", slog.String("domain", domainName), slog.Any("error", err))
		return nil, fmt.Errorf("failed to get domain IPs for %s: %w", domainName, err)
	}
	return db.collectDomainIPs(rows)
}

// DeleteDomainIP removes a specific IP address for a domain
func (db *DB) DeleteDomainIP(ctx context.Context, domainName, ipAddress string) error {
	query := `DELETE FROM domain_ips WHERE domain_name = ? AND ip_address = ?`
	result, err := db.db.ExecContext(ctx, query, domainName, ipAddress)
	if err != nil {
		db.log.Error("Failed to delete domain IP",
			slog.String("domain", domainName),
			slog.String("ip", ipAddress),
			slog.Any("error", err))
		return fmt.Errorf("failed to delete domain IP %s for %s: %w", ipAddress, domainName, err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("domain IP %s for %s not found", ipAddress, domainName)
	}

	db.log.Info("Domain IP deleted successfully",
		slog.String("domain", domainName),
		slog.String("ip", ipAddress))
	return nil
}

// GetAllDomainIPs retrieves all domain IP entries
func (db *DB) GetAllDomainIPs(ctx context.Context) ([]DomainIP, error) {
	query := `SELECT id, domain_name, ip_address, created_at, updated_at
			  FROM domain_ips ORDER BY domain_name, created_at DESC`

	rows, err := db.db.QueryContext(ctx, query)
	if err != nil {
		db.log.Error("Failed to get all domain IPs", slog.Any("error", err))
		return nil, fmt.Errorf("failed to get all domain IPs: %w", err)
	}
	return db.collectDomainIPs(rows)
}

// UpdateDomainIPUpdatedAt updates the updated_at timestamp for a domain IP record
func (db *DB) UpdateDomainIPUpdatedAt(ctx context.Context, domainName, ipAddress string) error {
	query := `UPDATE domain_ips SET updated_at = ? WHERE domain_name = ? AND ip_address = ?`
	result, err := db.db.ExecContext(ctx, query, db.currentTime(), domainName, ipAddress)
	if err != nil {
		db.log.Error("Failed to update domain IP updated_at",
			slog.String("domain", domainName),
			slog.String("ip", ipAddress),
			slog.Any("error", err))
		return fmt.Errorf("failed to update domain IP updated_at for %s/%s: %w", domainName, ipAddress, err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("domain IP %s for %s not found", ipAddress, domainName)
	}

	db.log.Debug("Domain IP updated_at refreshed",
		slog.String("domain", domainName),
		slog.String("ip", ipAddress))
	return nil
}

// DeleteExpiredDomainIPs deletes domain IP entries older than cutoff and returns the deleted records
func (db *DB) DeleteExpiredDomainIPs(ctx context.Context, cutoff time.Time) ([]DomainIP, error) {
	query := `DELETE FROM domain_ips WHERE updated_at < ?
	          RETURNING id, domain_name, ip_address, created_at, updated_at`

	rows, err := db.db.QueryContext(ctx, query, formatTime(cutoff))
	if err != nil {
		db.log.Error("Failed to delete expired domain IPs", slog.Any("error", err))
		return nil, fmt.Errorf("failed to delete expired domain IPs: %w", err)
	}
	deleted, err := db.collectDomainIPs(rows)
	if err != nil {
		return nil, err
	}

	db.log.Info("Expired domain IPs deleted", slog.Int("count", len(deleted)))
	return deleted, nil
}

// collectDomainIPs scans all domain IP rows and closes rows
func (db *DB) collectDomainIPs(rows *sql.Rows) ([]DomainIP, error) {
	defer func() { _ = rows.Close() }()

	var domainIPs []DomainIP
	for rows.Next() {
		domainIP, err := scanDomainIP(rows)
		if err != nil {
			db.log.Error("Failed to scan domain IP row", slog.Any("error", err))
			return nil, fmt.Errorf("failed to scan domain IP row: %w", err)
		}
		domainIPs = append(domainIPs, domainIP)
	}

	if err := rows.Err(); err != nil {
		db.log.Error("Failed to iterate domain IP rows", slog.Any("error", err))
		return nil, fmt.Errorf("failed to iterate domain IP rows: %w", err)
	}

	return domainIPs, nil
}

func scanDomain(rows *sql.Rows) (Domain, error) {
	var (
		domain               Domain
		createdAt, updatedAt string
	)
	if err := rows.Scan(&domain.DomainName, &createdAt, &updatedAt); err != nil {
		return Domain{}, err
	}
	var err error
	if domain.CreatedAt, err = parseTime(createdAt); err != nil {
		return Domain{}, err
	}
	if domain.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return Domain{}, err
	}
	return domain, nil
}

func scanDomainIP(rows *sql.Rows) (DomainIP, error) {
	var (
		domainIP             DomainIP
		createdAt, updatedAt string
	)
	if err := rows.Scan(
		&domainIP.ID,
		&domainIP.DomainName,
		&domainIP.IPAddress,
		&createdAt,
		&updatedAt,
	); err != nil {
		return DomainIP{}, err
	}
	var err error
	if domainIP.CreatedAt, err = parseTime(createdAt); err != nil {
		return DomainIP{}, err
	}
	if domainIP.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return DomainIP{}, err
	}
	return domainIP, nil
}
