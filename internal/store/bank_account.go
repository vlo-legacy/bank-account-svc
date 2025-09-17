package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type BankAccount struct {
	ID             uuid.UUID  `json:"id"`
	AccountNumber  string     `json:"account_number"`
	BankID         uuid.UUID  `json:"bank_id"`
	CountryCode    string     `json:"country_code"`
	AccountType    string     `json:"account_type"`
	AccountName    string     `json:"account_name"`
	SpamScore      *float64   `json:"spam_score"`
	TypeEnum       string     `json:"type_enum"`
	Classification string     `json:"classification"`
	Verified       bool       `json:"verified"`
	Status         int        `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	CreatedBy      *uuid.UUID `json:"created_by,omitempty"`
	UpdatedBy      *uuid.UUID `json:"updated_by,omitempty"`
}

type BankAccountCreateRequest struct {
	AccountNumber  string     `json:"account_number" binding:"required"`
	BankID         uuid.UUID  `json:"bank_id" binding:"required"`
	CountryCode    string     `json:"country_code" binding:"required"`
	AccountType    string     `json:"account_type" binding:"required"`
	AccountName    string     `json:"account_name" binding:"required"`
	SpamScore      *float64   `json:"spam_score"`
	TypeEnum       string     `json:"type_enum"`
	Classification string     `json:"classification"`
	Verified       bool       `json:"verified"`
	CreatedBy      *uuid.UUID `json:"created_by"`
}

type BankAccountUpdateRequest struct {
	AccountName    *string    `json:"account_name"`
	SpamScore      *float64   `json:"spam_score"`
	TypeEnum       *string    `json:"type_enum"`
	Classification *string    `json:"classification"`
	Verified       *bool      `json:"verified"`
	Status         *int       `json:"status"`
	UpdatedBy      *uuid.UUID `json:"updated_by"`
}

type BankAccountStore struct {
	db *sql.DB
}

// Create creates a new bank account
func (s *BankAccountStore) Create(ctx context.Context, req *BankAccountCreateRequest) (*BankAccount, error) {
	query := `
		INSERT INTO bank_account (
			id,
			account_number,
			bank_id,
			country_code,
			account_type,
			account_name,
			spam_score,
			type_enum,
			classification,
			verified,
			created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, account_number, bank_id, country_code, account_type, account_name, 
				  spam_score, type_enum, classification, verified, status, created_at, updated_at, created_by, updated_by
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	bankAccount := &BankAccount{
		ID: uuid.New(),
	}

	// Set defaults
	typeEnum := req.TypeEnum
	if typeEnum == "" {
		typeEnum = "personal"
	}

	classification := req.Classification
	if classification == "" {
		classification = "normal"
	}

	err := s.db.QueryRowContext(
		ctx,
		query,
		bankAccount.ID,
		req.AccountNumber,
		req.BankID,
		req.CountryCode,
		req.AccountType,
		req.AccountName,
		req.SpamScore,
		typeEnum,
		classification,
		req.Verified,
		req.CreatedBy,
	).Scan(
		&bankAccount.ID,
		&bankAccount.AccountNumber,
		&bankAccount.BankID,
		&bankAccount.CountryCode,
		&bankAccount.AccountType,
		&bankAccount.AccountName,
		&bankAccount.SpamScore,
		&bankAccount.TypeEnum,
		&bankAccount.Classification,
		&bankAccount.Verified,
		&bankAccount.Status,
		&bankAccount.CreatedAt,
		&bankAccount.UpdatedAt,
		&bankAccount.CreatedBy,
		&bankAccount.UpdatedBy,
	)

	if err != nil {
		switch {
		case strings.Contains(err.Error(), "duplicate key value violates unique constraint"):
			return nil, ErrConflict
		case strings.Contains(err.Error(), "violates foreign key constraint"):
			return nil, fmt.Errorf("invalid bank_id: %w", err)
		default:
			return nil, fmt.Errorf("create bank account: %w", err)
		}
	}

	return bankAccount, nil
}

// GetByID retrieves a bank account by ID
func (s *BankAccountStore) GetByID(ctx context.Context, id uuid.UUID) (*BankAccount, error) {
	query := `
		SELECT id, account_number, bank_id, country_code, account_type, account_name,
			   spam_score, type_enum, classification, verified, status, 
			   created_at, updated_at, created_by, updated_by
		FROM bank_account
		WHERE id = $1 AND status = 1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	bankAccount := &BankAccount{}
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&bankAccount.ID,
		&bankAccount.AccountNumber,
		&bankAccount.BankID,
		&bankAccount.CountryCode,
		&bankAccount.AccountType,
		&bankAccount.AccountName,
		&bankAccount.SpamScore,
		&bankAccount.TypeEnum,
		&bankAccount.Classification,
		&bankAccount.Verified,
		&bankAccount.Status,
		&bankAccount.CreatedAt,
		&bankAccount.UpdatedAt,
		&bankAccount.CreatedBy,
		&bankAccount.UpdatedBy,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get bank account by id: %w", err)
	}

	return bankAccount, nil
}

// GetByAccountNumber retrieves a bank account by account number
func (s *BankAccountStore) GetByAccountNumber(ctx context.Context, accountNumber string) (*BankAccount, error) {
	query := `
		SELECT id, account_number, bank_id, country_code, account_type, account_name,
			   spam_score, type_enum, classification, verified, status, 
			   created_at, updated_at, created_by, updated_by
		FROM bank_account
		WHERE account_number = $1 AND status = 1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	bankAccount := &BankAccount{}
	err := s.db.QueryRowContext(ctx, query, accountNumber).Scan(
		&bankAccount.ID,
		&bankAccount.AccountNumber,
		&bankAccount.BankID,
		&bankAccount.CountryCode,
		&bankAccount.AccountType,
		&bankAccount.AccountName,
		&bankAccount.SpamScore,
		&bankAccount.TypeEnum,
		&bankAccount.Classification,
		&bankAccount.Verified,
		&bankAccount.Status,
		&bankAccount.CreatedAt,
		&bankAccount.UpdatedAt,
		&bankAccount.CreatedBy,
		&bankAccount.UpdatedBy,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get bank account by account number: %w", err)
	}

	return bankAccount, nil
}

// GetByBankID retrieves bank accounts by bank ID with pagination
func (s *BankAccountStore) GetByBankID(ctx context.Context, bankID uuid.UUID, pg PaginatedQuery) ([]BankAccount, Metadata, error) {
	query := `
		SELECT COUNT(*) OVER(),
			   id, account_number, bank_id, country_code, account_type, account_name,
			   spam_score, type_enum, classification, verified, status, 
			   created_at, updated_at, created_by, updated_by
		FROM bank_account
		WHERE bank_id = $1 AND status = 1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, bankID, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get bank accounts by bank id: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	bankAccounts := []BankAccount{}

	for rows.Next() {
		var bankAccount BankAccount
		if err := rows.Scan(
			&totalRecords,
			&bankAccount.ID,
			&bankAccount.AccountNumber,
			&bankAccount.BankID,
			&bankAccount.CountryCode,
			&bankAccount.AccountType,
			&bankAccount.AccountName,
			&bankAccount.SpamScore,
			&bankAccount.TypeEnum,
			&bankAccount.Classification,
			&bankAccount.Verified,
			&bankAccount.Status,
			&bankAccount.CreatedAt,
			&bankAccount.UpdatedAt,
			&bankAccount.CreatedBy,
			&bankAccount.UpdatedBy,
		); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank account: %w", err)
		}
		bankAccounts = append(bankAccounts, bankAccount)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return bankAccounts, metadata, nil
}

// GetList retrieves all bank accounts with pagination and optional filters
func (s *BankAccountStore) GetList(ctx context.Context, bankID *uuid.UUID, countryCode string, accountType string, pg PaginatedQuery) ([]BankAccount, Metadata, error) {
	whereConditions := []string{"status = 1"}
	args := []interface{}{}
	argCount := 0

	if bankID != nil {
		argCount++
		whereConditions = append(whereConditions, fmt.Sprintf("bank_id = $%d", argCount))
		args = append(args, *bankID)
	}

	if countryCode != "" {
		argCount++
		whereConditions = append(whereConditions, fmt.Sprintf("country_code = $%d", argCount))
		args = append(args, countryCode)
	}

	if accountType != "" {
		argCount++
		whereConditions = append(whereConditions, fmt.Sprintf("account_type = $%d", argCount))
		args = append(args, accountType)
	}

	query := fmt.Sprintf(`
		SELECT COUNT(*) OVER(),
			   id, account_number, bank_id, country_code, account_type, account_name,
			   spam_score, type_enum, classification, verified, status, 
			   created_at, updated_at, created_by, updated_by
		FROM bank_account
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, strings.Join(whereConditions, " AND "), argCount+1, argCount+2)

	args = append(args, pg.limit(), pg.offset())

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get bank accounts list: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	bankAccounts := []BankAccount{}

	for rows.Next() {
		var bankAccount BankAccount
		if err := rows.Scan(
			&totalRecords,
			&bankAccount.ID,
			&bankAccount.AccountNumber,
			&bankAccount.BankID,
			&bankAccount.CountryCode,
			&bankAccount.AccountType,
			&bankAccount.AccountName,
			&bankAccount.SpamScore,
			&bankAccount.TypeEnum,
			&bankAccount.Classification,
			&bankAccount.Verified,
			&bankAccount.Status,
			&bankAccount.CreatedAt,
			&bankAccount.UpdatedAt,
			&bankAccount.CreatedBy,
			&bankAccount.UpdatedBy,
		); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank account: %w", err)
		}
		bankAccounts = append(bankAccounts, bankAccount)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return bankAccounts, metadata, nil
}

// Update updates a bank account
func (s *BankAccountStore) Update(ctx context.Context, id uuid.UUID, req *BankAccountUpdateRequest) (*BankAccount, error) {
	setParts := []string{"updated_at = NOW()"}
	args := []interface{}{}
	argCount := 0

	if req.AccountName != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("account_name = $%d", argCount))
		args = append(args, *req.AccountName)
	}

	if req.SpamScore != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("spam_score = $%d", argCount))
		args = append(args, *req.SpamScore)
	}

	if req.TypeEnum != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("type_enum = $%d", argCount))
		args = append(args, *req.TypeEnum)
	}

	if req.Classification != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("classification = $%d", argCount))
		args = append(args, *req.Classification)
	}

	if req.Verified != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("verified = $%d", argCount))
		args = append(args, *req.Verified)
	}

	if req.Status != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("status = $%d", argCount))
		args = append(args, *req.Status)
	}

	if req.UpdatedBy != nil {
		argCount++
		setParts = append(setParts, fmt.Sprintf("updated_by = $%d", argCount))
		args = append(args, *req.UpdatedBy)
	}

	if len(setParts) == 1 { // Only updated_at was set
		return nil, fmt.Errorf("no fields to update")
	}

	argCount++
	args = append(args, id)

	query := fmt.Sprintf(`
		UPDATE bank_account 
		SET %s
		WHERE id = $%d AND status = 1
		RETURNING id, account_number, bank_id, country_code, account_type, account_name,
				  spam_score, type_enum, classification, verified, status, 
				  created_at, updated_at, created_by, updated_by
	`, strings.Join(setParts, ", "), argCount)

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	bankAccount := &BankAccount{}
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&bankAccount.ID,
		&bankAccount.AccountNumber,
		&bankAccount.BankID,
		&bankAccount.CountryCode,
		&bankAccount.AccountType,
		&bankAccount.AccountName,
		&bankAccount.SpamScore,
		&bankAccount.TypeEnum,
		&bankAccount.Classification,
		&bankAccount.Verified,
		&bankAccount.Status,
		&bankAccount.CreatedAt,
		&bankAccount.UpdatedAt,
		&bankAccount.CreatedBy,
		&bankAccount.UpdatedBy,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update bank account: %w", err)
	}

	return bankAccount, nil
}

// Delete soft deletes a bank account by setting status to 0
func (s *BankAccountStore) Delete(ctx context.Context, id uuid.UUID, deletedBy *uuid.UUID) error {
	query := `
		UPDATE bank_account 
		SET status = 0, updated_at = NOW(), updated_by = $2
		WHERE id = $1 AND status = 1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, id, deletedBy)
	if err != nil {
		return fmt.Errorf("delete bank account: %w", err)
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

// Exists checks if a bank account exists by account number
func (s *BankAccountStore) Exists(ctx context.Context, accountNumber string) (bool, error) {
	query := `
		SELECT EXISTS(SELECT 1 FROM bank_account WHERE account_number = $1 AND status = 1)
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var exists bool
	err := s.db.QueryRowContext(ctx, query, accountNumber).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check bank account exists: %w", err)
	}

	return exists, nil
}
