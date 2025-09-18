package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type BankAccountBlacklist struct {
	ID            uuid.UUID `json:"id"`
	BankID        uuid.UUID `json:"bank_id"`
	BankName      string    `json:"bank_name"`
	BankImageURL  string    `json:"bank_image_url"`
	BankCode      string    `json:"bank_code"`
	AccountNumber string    `json:"account_number"`
	AccountName   string    `json:"account_name"`
	Status        int       `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type BankAccountBlacklistDetail struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	UserName    string    `json:"user_name"`
	Phone       string    `json:"phone"`
	Avatar      *string   `json:"avatar"`
	Description *string   `json:"description"`
	Reason      *string   `json:"reason"`
	SpamType    int       `json:"spam_type"`
}

type ReportByAccount struct {
	UserIdReported uuid.UUID `json:"user_id_reported"`
	FullName       string    `json:"full_name"`
	Avatar         *string   `json:"avatar"`
	Status         int       `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	Description    *string   `json:"description"`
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
	// Check if user already reported this account number for this specific bank
	exists, err := s.HasUserReportedAccount(ctx, req.UserID, req.BankID, req.AccountNumber)
	if err != nil {
		return nil, fmt.Errorf("check user report duplicate: %w", err)
	}
	if exists {
		return nil, ErrConflict
	}

	query := `
		INSERT INTO bank_blacklist (bank_id, country_code, account_type, account_name, account_number, user_id, description, evidence, created_by, spam_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, %d)
		RETURNING id, account_number, account_name, status
	`

	// 0: normal, 1: spam, 2: scam, 3: warning
	query = fmt.Sprintf(query, 1)

	fmt.Println("query", query)

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	row := s.db.QueryRowContext(ctx, query, req.BankID, req.CountryCode, req.AccountType, req.AccountName, req.AccountNumber, req.UserID, req.Description, req.Evidence, req.CreatedBy)

	var blacklist BankAccountBlacklistResponse
	err = row.Scan(&blacklist.ID, &blacklist.AccountNumber, &blacklist.AccountName, &blacklist.Status)
	return &blacklist, err
}

// HasUserReportedAccount checks if a user has already reported a specific account number from a specific bank
func (s *BankAccountBlacklistStore) HasUserReportedAccount(ctx context.Context, userID uuid.UUID, bankID uuid.UUID, accountNumber string) (bool, error) {
	query := `
		SELECT EXISTS(
			SELECT 1 FROM bank_blacklist 
			WHERE user_id = $1 AND bank_id = $2 AND account_number = $3 AND status != -1
		)
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var exists bool
	err := s.db.QueryRowContext(ctx, query, userID, bankID, accountNumber).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check user reported account: %w", err)
	}

	return exists, nil
}

func (s *BankAccountBlacklistStore) AcceptSpam(ctx context.Context, id uuid.UUID, status int, updatedBy *uuid.UUID, reason string) error {
	query := `
		UPDATE bank_blacklist 
		SET status = $2, updated_at = NOW(), approved_by = $3, reason = $4
		WHERE id = $1 AND status = 0
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, id, status, updatedBy, reason)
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
		SELECT COUNT(*) OVER(), bl.id, bank.id, bank.name as bank_name, bank.image_url as bank_image_url, bl.account_number, bl.account_name, bl.status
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
		if err := rows.Scan(&totalRecords, &b.ID, &b.BankID, &b.BankName, &b.BankImageURL, &b.AccountNumber, &b.AccountName, &b.Status); err != nil {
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

	if len(*accountNumber) > 0 {
		conditions = append(conditions, fmt.Sprintf("AND account_number = '%s'", *accountNumber))
	}

	if status != nil {
		conditions = append(conditions, fmt.Sprintf("AND status = %d", *status))
	}

	query := `
		SELECT COUNT(*) OVER(), bl.id, bank.id, bank.name as bank_name, bank.code as bank_code, bl.account_number, bl.account_name, bl.status, bl.created_at
		FROM bank_blacklist bl
		LEFT JOIN bank ON bank.id = bl.bank_id
		WHERE 1=1 %s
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
		if err := rows.Scan(&totalRecords, &b.ID, &b.BankID, &b.BankName, &b.BankCode, &b.AccountNumber, &b.AccountName, &b.Status, &b.CreatedAt); err != nil {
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

func (s *BankAccountBlacklistStore) CountReportByAccountNumber(ctx context.Context, bankID uuid.UUID, accountNumber string, id uuid.UUID) (int, error) {
	query := `
		SELECT COUNT(*) FROM bank_blacklist WHERE bank_id = $1 AND account_number = $2 AND status != -1 AND id != $3
	`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var count int
	err := s.db.QueryRowContext(ctx, query, bankID, accountNumber, id).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count report by account number: %w", err)
	}

	return count, nil
}

func (s *BankAccountBlacklistStore) GetByReportByAccount(ctx context.Context, bankID uuid.UUID, accountNumber string, pg PaginatedQuery) ([]ReportByAccount, Metadata, error) {
	query := `
		SELECT COUNT(*) OVER(), bl.user_id, users.full_name, users.avatar, bl.status, bl.created_at, bl.description
		FROM bank_blacklist bl
		LEFT JOIN users ON users.id = bl.user_id
		WHERE bl.bank_id = $1 AND bl.account_number = $2 AND bl.status != -1
		ORDER BY bl.created_at DESC
		LIMIT $3 OFFSET $4
	`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, bankID, accountNumber, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get bank account blacklist list: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	report := []ReportByAccount{}

	for rows.Next() {
		var r ReportByAccount
		if err := rows.Scan(&totalRecords, &r.UserIdReported, &r.FullName, &r.Avatar, &r.Status, &r.CreatedAt, &r.Description); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan report by account: %w", err)
		}
		if r.Avatar != nil {
			avatar := GetFileURL(*r.Avatar)
			r.Avatar = &avatar
		}
		report = append(report, r)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return report, metadata, nil
}

func (s *BankAccountBlacklistStore) GetByID(ctx context.Context, id uuid.UUID) (*BankAccountBlacklistDetail, error) {
	query := `
		SELECT bl.id, bl.user_id, u.full_name as full_name, u.phone, u.avatar, bl.description, bl.reason, bl.spam_type
		FROM bank_blacklist bl
		LEFT JOIN users u ON u.id = bl.user_id
		WHERE bl.id = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var blacklist BankAccountBlacklistDetail
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&blacklist.ID, &blacklist.UserID, &blacklist.UserName, &blacklist.Phone, &blacklist.Avatar, &blacklist.Description, &blacklist.Reason,
		&blacklist.SpamType,
	)

	if blacklist.Avatar != nil {
		avatar := GetFileURL(*blacklist.Avatar)
		blacklist.Avatar = &avatar
	}

	return &blacklist, err
}
