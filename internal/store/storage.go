package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/env"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource already exists")
	QueryTimeoutDuration = time.Duration(env.GetInt("QUERY_TIMEOUT_DURATION", 10000)) * time.Millisecond
)

type Storage struct {
	Users interface {
		GetByID(context.Context, uuid.UUID) (*User, error)
		CreateOrUpdate(ctx context.Context, user *User) error
		Delete(ctx context.Context, userID uuid.UUID) error
	}
	Banks interface {
		GetListActive(ctx context.Context, pg PaginatedQuery) ([]BankActive, Metadata, error)

		Create(ctx context.Context, req *BankCreateRequest) (*Bank, error)
		GetByID(ctx context.Context, id uuid.UUID) (*Bank, error)
		GetByCode(ctx context.Context, code string) (*Bank, error)
		GetList(ctx context.Context, keyword *string, pg PaginatedQuery) ([]Bank, Metadata, error)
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
		Exists(ctx context.Context, accountNumber string, bankID uuid.UUID) (bool, error)

		GetListByAdmin(ctx context.Context, accountNumber *string, pg PaginatedQuery) ([]BankAccountResponseAdmin, Metadata, error)
		UpdateReason(ctx context.Context, id uuid.UUID, reason string) error
		UpdateLabel(ctx context.Context, id uuid.UUID, label int, updatedBy *uuid.UUID) error
	}
	BankAccountBlacklists interface {
		Create(ctx context.Context, req *BankAccountBlacklistCreateRequest) (*BankAccountBlacklistResponse, error)
		GetList(ctx context.Context, userID *uuid.UUID, keyWord *string, status *int, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error)
		GetListByAdmin(ctx context.Context, accountNumber *string, status *int, pg PaginatedQuery) ([]BankAccountBlacklist, Metadata, error)
		GetByReportByAccount(ctx context.Context, bankID *uuid.UUID, bankCode *string, accountNumber string, pg PaginatedQuery) ([]ReportByAccount, Metadata, error)
		CountReportByAccountNumber(ctx context.Context, bankID *uuid.UUID, accountNumber string, bankCode *string) (int, error)
		GetByID(ctx context.Context, userId uuid.UUID, accountNumber string, bankID *uuid.UUID, bankCode *string) (*BankAccountBlacklistDetail, error)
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
