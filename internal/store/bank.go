package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Bank struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Code        string     `json:"code"`
	SwiftCode   *string    `json:"swift_code,omitempty"`
	Hotline     *string    `json:"hotline,omitempty"`
	ImageURL    *string    `json:"image_url,omitempty"`
	Status      int        `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	UpdatedBy   *uuid.UUID `json:"updated_by,omitempty"`
	Description *string    `json:"description,omitempty"`
}

type BankActive struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	SwiftCode   *string   `json:"swiftCode,omitempty"`
	ImageURL    *string   `json:"imageUrl,omitempty"`
	Hotline     *string   `json:"hotline,omitempty"`
	Description *string   `json:"description,omitempty"`
	Status      int       `json:"status"`
}

type BankCreateRequest struct {
	Name        string     `json:"name" validate:"required,max=255"`
	Code        string     `json:"code" validate:"required,max=10"`
	SwiftCode   *string    `json:"swift_code,omitempty" validate:"omitempty,max=11"`
	Hotline     *string    `json:"hotline,omitempty" validate:"omitempty,max=50"`
	ImageURL    *string    `json:"image_url,omitempty" validate:"omitempty,max=255"`
	Status      int        `json:"status" validate:"oneof=0 1"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	Description *string    `json:"description,omitempty"`
}

type BankUpdateRequest struct {
	Name        *string    `json:"name,omitempty" validate:"omitempty,max=255"`
	Code        *string    `json:"code,omitempty" validate:"omitempty,max=10"`
	SwiftCode   *string    `json:"swift_code,omitempty" validate:"omitempty,max=11"`
	Hotline     *string    `json:"hotline,omitempty" validate:"omitempty,max=50"`
	ImageURL    *string    `json:"image_url,omitempty" validate:"omitempty,max=255"`
	Status      *int       `json:"status,omitempty" validate:"omitempty,oneof=0 1"`
	Description *string    `json:"description,omitempty"`
	UpdatedBy   *uuid.UUID `json:"updated_by,omitempty"`
}

type BankStore struct {
	db *sql.DB
}

func (s *BankStore) Create(ctx context.Context, req *BankCreateRequest) (*Bank, error) {
	query := `
		INSERT INTO bank (
			id, name, code, swift_code, hotline, image_url, status, created_by, description
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, name, code, swift_code, hotline, image_url, status, created_at, updated_at, created_by, updated_by, description
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	id := uuid.New()
	var bank Bank

	err := s.db.QueryRowContext(
		ctx, query,
		id, req.Name, req.Code, req.SwiftCode, req.Hotline, req.ImageURL, req.Status, req.CreatedBy, req.Description,
	).Scan(
		&bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.Hotline,
		&bank.ImageURL, &bank.Status, &bank.CreatedAt, &bank.UpdatedAt,
		&bank.CreatedBy, &bank.UpdatedBy, &bank.Description,
	)

	if err != nil {
		if strings.Contains(err.Error(), `duplicate key value violates unique constraint "bank_code_key"`) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create bank: %w", err)
	}

	return &bank, nil
}

func (s *BankStore) GetByID(ctx context.Context, id uuid.UUID) (*Bank, error) {
	query := `
		SELECT id, name, code, swift_code, hotline, image_url, status, created_at, updated_at, created_by, updated_by
		FROM bank
		WHERE id = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var bank Bank
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.Hotline,
		&bank.ImageURL, &bank.Status, &bank.CreatedAt, &bank.UpdatedAt,
		&bank.CreatedBy, &bank.UpdatedBy,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get bank by id: %w", err)
	}

	return &bank, nil
}

func (s *BankStore) GetByCode(ctx context.Context, code string) (*Bank, error) {
	query := `
		SELECT id, name, code, swift_code, hotline, image_url, status, created_at, updated_at, created_by, updated_by
		FROM bank
		WHERE code = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var bank Bank
	err := s.db.QueryRowContext(ctx, query, code).Scan(
		&bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.Hotline,
		&bank.ImageURL, &bank.Status, &bank.CreatedAt, &bank.UpdatedAt,
		&bank.CreatedBy, &bank.UpdatedBy,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get bank by code: %w", err)
	}

	return &bank, nil
}

func (s *BankStore) GetList(ctx context.Context, keyword *string, pg PaginatedQuery) ([]Bank, Metadata, error) {
	conditions := []string{}

	if len(*keyword) > 0 {
		conditions = append(conditions,
			fmt.Sprintf("lower(name) LIKE '%%%s%%'", strings.ToLower(*keyword)),
			fmt.Sprintf("lower(code) LIKE '%%%s%%'", strings.ToLower(*keyword)),
		)
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " OR ")
	}

	fmt.Println(whereClause)

	query := fmt.Sprintf(`
		SELECT 
			COUNT(*) OVER(),
			id, name, code, swift_code, hotline, image_url, status, created_at, updated_at, created_by, updated_by, description
		FROM bank
		%s
		ORDER BY name ASC
		LIMIT $1 OFFSET $2
	`, whereClause)

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("query banks: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	banks := []Bank{}

	for rows.Next() {
		var bank Bank
		err := rows.Scan(
			&totalRecords,
			&bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.Hotline,
			&bank.ImageURL, &bank.Status, &bank.CreatedAt, &bank.UpdatedAt,
			&bank.CreatedBy, &bank.UpdatedBy, &bank.Description,
		)
		if err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank: %w", err)
		}
		if bank.ImageURL != nil {
			bankImageURL := GetFileURL(*bank.ImageURL)
			bank.ImageURL = &bankImageURL
		}
		banks = append(banks, bank)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return banks, metadata, nil
}

func (s *BankStore) GetListActive(ctx context.Context, pg PaginatedQuery) ([]BankActive, Metadata, error) {
	query := `
		SELECT COUNT(*) OVER(), id, name, code, swift_code, image_url, hotline, description, status
		FROM bank
		WHERE status = 1
		ORDER BY code ASC
		LIMIT $1 OFFSET $2
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("get list active banks: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	var banks []BankActive

	for rows.Next() {
		var bank BankActive
		err := rows.Scan(&totalRecords, &bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.ImageURL, &bank.Hotline, &bank.Description, &bank.Status)
		if err != nil {
			return nil, Metadata{}, fmt.Errorf("scan bank: %w", err)
		}
		if bank.ImageURL != nil {
			bankImageURL := GetFileURL(*bank.ImageURL)
			bank.ImageURL = &bankImageURL
		}
		banks = append(banks, bank)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return banks, metadata, nil
}

func (s *BankStore) Update(ctx context.Context, id uuid.UUID, req *BankUpdateRequest) (*Bank, error) {
	setParts := []string{}
	args := []interface{}{}
	argIndex := 1

	if req.Name != nil {
		setParts = append(setParts, fmt.Sprintf("name = $%d", argIndex))
		args = append(args, *req.Name)
		argIndex++
	}

	if req.Code != nil {
		setParts = append(setParts, fmt.Sprintf("code = $%d", argIndex))
		args = append(args, *req.Code)
		argIndex++
	}

	if req.SwiftCode != nil {
		setParts = append(setParts, fmt.Sprintf("swift_code = $%d", argIndex))
		args = append(args, *req.SwiftCode)
		argIndex++
	}

	if req.Hotline != nil {
		setParts = append(setParts, fmt.Sprintf("hotline = $%d", argIndex))
		args = append(args, *req.Hotline)
		argIndex++
	}

	if req.ImageURL != nil {
		setParts = append(setParts, fmt.Sprintf("image_url = $%d", argIndex))
		args = append(args, *req.ImageURL)
		argIndex++
	}

	if req.Status != nil {
		setParts = append(setParts, fmt.Sprintf("status = $%d", argIndex))
		args = append(args, *req.Status)
		argIndex++
	}

	if req.UpdatedBy != nil {
		setParts = append(setParts, fmt.Sprintf("updated_by = $%d", argIndex))
		args = append(args, *req.UpdatedBy)
		argIndex++
	}

	if req.Description != nil {
		setParts = append(setParts, fmt.Sprintf("description = $%d", argIndex))
		args = append(args, *req.Description)
		argIndex++
	}

	if len(setParts) == 0 {
		return s.GetByID(ctx, id)
	}

	setParts = append(setParts, "updated_at = NOW()")

	query := fmt.Sprintf(`
		UPDATE bank
		SET %s
		WHERE id = $%d
		RETURNING id, name, code, swift_code, hotline, image_url, status, created_at, updated_at, created_by, updated_by, description
	`, strings.Join(setParts, ", "), argIndex)

	args = append(args, id)

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var bank Bank
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&bank.ID, &bank.Name, &bank.Code, &bank.SwiftCode, &bank.Hotline,
		&bank.ImageURL, &bank.Status, &bank.CreatedAt, &bank.UpdatedAt,
		&bank.CreatedBy, &bank.UpdatedBy, &bank.Description,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		if strings.Contains(err.Error(), `duplicate key value violates unique constraint "bank_code_key"`) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("update bank: %w", err)
	}

	return &bank, nil
}

func (s *BankStore) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM bank WHERE id = $1`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete bank: %w", err)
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

func (s *BankStore) Exists(ctx context.Context, code string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM bank WHERE code = $1)`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var exists bool
	err := s.db.QueryRowContext(ctx, query, code).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check bank exists: %w", err)
	}

	return exists, nil
}
