package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/env"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource already exists")
	QueryTimeoutDuration = time.Duration(env.GetInt("QUERY_TIMEOUT_DURATION", 10000)) * time.Millisecond
)

type Storage struct {
	Users interface {
		GetByID(context.Context, uuid.UUID) (*User, error)
	}
	Banks interface {
		Create(ctx context.Context, req *BankCreateRequest) (*Bank, error)
		GetByID(ctx context.Context, id uuid.UUID) (*Bank, error)
		GetByCode(ctx context.Context, code string) (*Bank, error)
		GetList(ctx context.Context, status *int, pg PaginatedQuery) ([]Bank, Metadata, error)
		Update(ctx context.Context, id uuid.UUID, req *BankUpdateRequest) (*Bank, error)
		Delete(ctx context.Context, id uuid.UUID) error
		Exists(ctx context.Context, code string) (bool, error)
	}
	BankAccounts interface {
		Create(ctx context.Context, req *BankAccountCreateRequest) (*BankAccount, error)
		GetByID(ctx context.Context, id uuid.UUID) (*BankAccount, error)
		GetByAccountNumber(ctx context.Context, accountNumber string) (*BankAccount, error)
		GetByBankID(ctx context.Context, bankID uuid.UUID, pg PaginatedQuery) ([]BankAccount, Metadata, error)
		GetList(ctx context.Context, bankID *uuid.UUID, countryCode string, typeEnum string, pg PaginatedQuery) ([]BankAccount, Metadata, error)
		Update(ctx context.Context, id uuid.UUID, req *BankAccountUpdateRequest) (*BankAccount, error)
		Delete(ctx context.Context, id uuid.UUID, deletedBy *uuid.UUID) error
		Exists(ctx context.Context, accountNumber string) (bool, error)
	}
	BankAccountBlacklists interface {
		Create(ctx context.Context, req *BankAccountBlacklistCreateRequest) (*BankAccountBlacklistResponse, error)
		AcceptSpam(ctx context.Context, accountNumber string, status int, updatedBy *uuid.UUID) error
		// GetByID(ctx context.Context, id uuid.UUID) (*BankAccountBlacklist, error)
		// GetByAccountInfo(ctx context.Context, bankID uuid.UUID, countryCode, accountType, accountNumber string) (*BankAccountBlacklist, error)
		// GetByUserID(ctx context.Context, userID uuid.UUID, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error)
		// GetByBankID(ctx context.Context, bankID uuid.UUID, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error)
		GetList(ctx context.Context, userID *uuid.UUID, accountNumber *string, status *int, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error)
		// Update(ctx context.Context, id uuid.UUID, req *BankAccountBlacklistUpdateRequest) (*BankAccountBlacklist, error)
		// Delete(ctx context.Context, id uuid.UUID, deletedBy *uuid.UUID) error
		// Exists(ctx context.Context, bankID uuid.UUID, countryCode, accountType, accountNumber string) (bool, error)
		// IsBlacklisted(ctx context.Context, bankID uuid.UUID, countryCode, accountType, accountNumber string) (bool, error)
		// DeleteByAccountInfo(ctx context.Context, bankID uuid.UUID, countryCode, accountType, accountNumber string, deletedBy *uuid.UUID) error
	}
}

func NewStorage(db *sql.DB) Storage {
	return Storage{
		Users:                 &UserStore{db},
		Banks:                 &BankStore{db},
		BankAccounts:          &BankAccountStore{db},
		BankAccountBlacklists: &BankAccountBlacklistStore{db},
	}
}

func withTx(db *sql.DB, ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}
