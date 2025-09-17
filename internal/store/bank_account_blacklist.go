package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type BankAccountBlacklist struct {
	ID            uuid.UUID `json:"id"`
	BankID        uuid.UUID `json:"bank_id"`
	BankName      string    `json:"bank_name"`
	BankImageURL  string    `json:"bank_image_url"`
	AccountNumber string    `json:"account_number"`
	Status        int       `json:"status"`
}

type BankAccountBlacklistResponse struct {
	ID            uuid.UUID `json:"id"`
	AccountNumber string    `json:"account_number"`
	AccountName   string    `json:"account_name"`
	Status        int       `json:"status"`
}

type BankAccountBlacklistCreateRequest struct {
	BankID        uuid.UUID  `json:"bank_id" binding:"required"`
	CountryCode   string     `json:"country_code" binding:"required"`
	AccountType   int        `json:"account_type" binding:"required"`
	AccountName   *string    `json:"account_name,omitempty"`
	AccountNumber string     `json:"account_number" binding:"required"`
	UserID        uuid.UUID  `json:"user_id" binding:"required"`
	Reason        *string    `json:"reason,omitempty"`
	Description   *string    `json:"description,omitempty"`
	Evidence      *string    `json:"evidence,omitempty"`
	CreatedBy     *uuid.UUID `json:"created_by"`
}

type BankAccountBlacklistUpdateRequest struct {
	Status    *int       `json:"status"`
	UpdatedBy *uuid.UUID `json:"updated_by"`
}

type BankAccountBlacklistStore struct {
	db *sql.DB
}

func (s *BankAccountBlacklistStore) Create(ctx context.Context, req *BankAccountBlacklistCreateRequest) (*BankAccountBlacklistResponse, error) {
	// Check if user already reported this account number
	exists, err := s.HasUserReportedAccount(ctx, req.UserID, req.AccountNumber)
	if err != nil {
		return nil, fmt.Errorf("check user report duplicate: %w", err)
	}
	if exists {
		return nil, ErrConflict
	}

	query := `
		INSERT INTO bank_blacklist (bank_id, country_code, account_type, account_name, account_number, user_id, reason, description, evidence, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, account_number, account_name, status
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	row := s.db.QueryRowContext(ctx, query, req.BankID, req.CountryCode, req.AccountType, req.AccountName, req.AccountNumber, req.UserID, req.Reason, req.Description, req.Evidence, req.CreatedBy)

	var blacklist BankAccountBlacklistResponse
	err = row.Scan(&blacklist.ID, &blacklist.AccountNumber, &blacklist.AccountName, &blacklist.Status)
	return &blacklist, err
}

// HasUserReportedAccount checks if a user has already reported a specific account number
func (s *BankAccountBlacklistStore) HasUserReportedAccount(ctx context.Context, userID uuid.UUID, accountNumber string) (bool, error) {
	query := `
		SELECT EXISTS(
			SELECT 1 FROM bank_blacklist 
			WHERE user_id = $1 AND account_number = $2 AND status != -1
		)
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var exists bool
	err := s.db.QueryRowContext(ctx, query, userID, accountNumber).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check user reported account: %w", err)
	}

	return exists, nil
}

func (s *BankAccountBlacklistStore) AcceptSpam(ctx context.Context, accountNumber string, status int, updatedBy *uuid.UUID) error {
	query := `
		UPDATE bank_blacklist 
		SET status = $2, updated_at = NOW(), approved_by = $3
		WHERE account_number = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, accountNumber, status, updatedBy)
	if err != nil {
		return fmt.Errorf("accept spam: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *BankAccountBlacklistStore) GetList(ctx context.Context, userID *uuid.UUID, accountNumber *string, status *int, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error) {
	conditions := []string{}

	if accountNumber != nil {
		conditions = append(conditions, fmt.Sprintf("AND account_number = '%s'", *accountNumber))
	}

	if status != nil {
		conditions = append(conditions, fmt.Sprintf("AND status = %d", *status))
	}

	query := `
		SELECT COUNT(*) OVER(), bl.id, bank.id, bank.name as bank_name, bank.image_url as bank_image_url, bl.account_number, bl.status
		FROM bank_blacklist bl
		LEFT JOIN bank ON bank.id = bl.bank_id
		WHERE bl.user_id = $1 %s
		ORDER BY bl.created_at DESC 
		LIMIT $2 OFFSET $3
	`

	query = fmt.Sprintf(query, strings.Join(conditions, " "))

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, userID, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get bank account blacklist list: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	blacklist := []BankAccountBlacklist{}

	for rows.Next() {
		var b BankAccountBlacklist
		if err := rows.Scan(&totalRecords, &b.ID, &b.BankID, &b.BankName, &b.BankImageURL, &b.AccountNumber, &b.Status); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank account blacklist: %w", err)
		}
		// Apply GetFileURL transformation after scanning
		if b.BankImageURL != "" {
			b.BankImageURL = GetFileURL(b.BankImageURL)
		}
		blacklist = append(blacklist, b)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return blacklist, metadata, nil
}

func (s *BankAccountBlacklistStore) GetListByAdmin(ctx context.Context, accountNumber *string, status *int, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error) {
	conditions := []string{}

	if accountNumber != nil {
		conditions = append(conditions, fmt.Sprintf("AND account_number = '%s'", *accountNumber))
	}

	if status != nil {
		conditions = append(conditions, fmt.Sprintf("AND status = %d", *status))
	}

	query := `
		SELECT COUNT(*) OVER(), bl.id, bank.id, bank.name as bank_name, bank.image_url as bank_image_url, bl.account_number, bl.status
		FROM bank_blacklist bl
		LEFT JOIN bank ON bank.id = bl.bank_id
		ORDER BY bl.created_at DESC
		LIMIT $1 OFFSET $2
	`

	query = fmt.Sprintf(query, strings.Join(conditions, " "))

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get bank account blacklist list by admin: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	blacklist := []BankAccountBlacklist{}

	for rows.Next() {
		var b BankAccountBlacklist
		if err := rows.Scan(&totalRecords, &b.ID, &b.BankID, &b.BankName, &b.BankImageURL, &b.AccountNumber, &b.Status); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank account blacklist: %w", err)
		}
		blacklist = append(blacklist, b)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return blacklist, metadata, nil
}
