package main

import (
	"errors"
	"net/http"
	"strconv"

	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (app *application) getBanksHandler(w http.ResponseWriter, r *http.Request) {
	pg, err := store.PaginatedQuery{Page: 1, PageSize: 20}.Parse(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Parse status filter
	var status *int
	statusStr := r.URL.Query().Get("status")
	if statusStr != "" {
		statusVal, err := strconv.Atoi(statusStr)
		if err != nil {
			app.badRequestResponse(w, r, errors.New("invalid status parameter"))
			return
		}
		status = &statusVal
	}

	ctx := r.Context()

	banks, metadata, err := app.store.Banks.GetList(ctx, status, pg)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, banks, metadata); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

func (app *application) createBankHandler(w http.ResponseWriter, r *http.Request) {
	var payload store.BankCreateRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Set created_by from context
	userID := getUserIdFromContext(r)
	payload.CreatedBy = &userID

	ctx := r.Context()

	bank, err := app.store.Banks.Create(ctx, &payload)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrConflict):
			app.conflictResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusCreated, bank); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

func (app *application) getBankHandler(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID"))
		return
	}

	ctx := r.Context()

	bank, err := app.store.Banks.GetByID(ctx, id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, bank); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

func (app *application) updateBankHandler(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID"))
		return
	}

	var payload store.BankUpdateRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Set updated_by from context
	userID := getUserIdFromContext(r)
	payload.UpdatedBy = &userID

	ctx := r.Context()

	bank, err := app.store.Banks.Update(ctx, id, &payload)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		case errors.Is(err, store.ErrConflict):
			app.conflictResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, bank); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

func (app *application) patchBankHandler(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID"))
		return
	}

	var payload store.BankUpdateRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Set updated_by from context
	userID := getUserIdFromContext(r)
	payload.UpdatedBy = &userID

	ctx := r.Context()

	bank, err := app.store.Banks.Update(ctx, id, &payload)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		case errors.Is(err, store.ErrConflict):
			app.conflictResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, bank); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

func (app *application) deleteBankHandler(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID"))
		return
	}

	ctx := r.Context()

	err = app.store.Banks.Delete(ctx, id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type AcceptSpamRequestRequest struct {
	AccountNumber string `json:"account_number" validate:"required,max=50"`
}

// CreateAdminBankBlacklistRequest represents the request structure for CMS admin to create bank blacklist
type CreateAdminBankBlacklistRequest struct {
	BankID        string  `json:"bank_id" validate:"required,uuid"`
	CountryCode   string  `json:"country_code" validate:"required,max=10"`
	AccountType   int     `json:"account_type" validate:"omitempty,oneof=0 1 2" default:"0" description:"0: personal, 1: business, 2: unknown"`
	AccountNumber string  `json:"account_number" validate:"required,max=100"`
	AccountName   string  `json:"account_name" validate:"required,max=255"`
	Reason        *string `json:"reason,omitempty" validate:"omitempty,max=500"`
	Description   *string `json:"description,omitempty" validate:"omitempty,max=1000"`
	UserID        string  `json:"user_id" validate:"required,uuid"`
}

const (
	ACCOUNT_TYPE_PERSONAL = iota
	ACCOUNT_TYPE_BUSINESS
	ACCOUNT_TYPE_UNKNOWN
)

// AcceptSpamRequest godoc
//
//	@Summary		Accept spam request
//	@Description	Accept a spam request
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		AcceptSpamRequestRequest	true	"Accept spam request payload"
//	@Success		200		{object}	nil
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank-account-blacklist/accept-spam [patch]
func (app *application) acceptSpamRequestHandler(w http.ResponseWriter, r *http.Request) {
	var payload AcceptSpamRequestRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	userID := getUserIdFromContext(r)

	statusAccept := 1

	err := app.store.BankAccountBlacklists.AcceptSpam(r.Context(), payload.AccountNumber, statusAccept, &userID)
	if err == store.ErrNotFound {
		app.notFoundResponse(w, r, err)
		return
	}
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, nil); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// AcceptSpamRequest godoc
//
//	@Summary		Reject spam request
//	@Description	Reject a spam request
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		AcceptSpamRequestRequest	true	"Reject spam request payload"
//	@Success		200		{object}	nil
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank-account-blacklist/reject-spam [patch]
func (app *application) rejectSpamRequestHandler(w http.ResponseWriter, r *http.Request) {
	var payload AcceptSpamRequestRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	userID := getUserIdFromContext(r)

	statusReject := 2

	err := app.store.BankAccountBlacklists.AcceptSpam(r.Context(), payload.AccountNumber, statusReject, &userID)
	if err == store.ErrNotFound {
		app.notFoundResponse(w, r, err)
		return
	}
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, nil); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// CreateAdminBankBlacklist godoc
//
//	@Summary		Create bank account blacklist by admin
//	@Description	Create a new bank account blacklist entry by admin with auto-approval and bank account creation
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateAdminBankBlacklistRequest	true	"Admin bank blacklist payload"
//	@Success		201		{object}	store.BankAccountBlacklist
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank-account-blacklist/create [post]
func (app *application) createAdminBankBlacklistHandler(w http.ResponseWriter, r *http.Request) {
	var payload CreateAdminBankBlacklistRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Validate payload
	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Parse UUIDs
	bankID, err := uuid.Parse(payload.BankID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank_id format"))
		return
	}

	userID, err := uuid.Parse(payload.UserID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid user_id format"))
		return
	}

	adminID := getUserIdFromContext(r)
	ctx := r.Context()

	// First, create or update the bank account
	bankAccountPayload := store.BankAccountCreateRequest{
		AccountNumber:  payload.AccountNumber,
		BankID:         bankID,
		CountryCode:    payload.CountryCode,
		AccountName:    payload.AccountName,
		TypeEnum:       payload.AccountType,
		Classification: 0,    // Mark as spam since it's being blacklisted
		Verified:       true, // Admin verified
		CreatedBy:      &adminID,
	}

	// Check if bank account already exists
	existingAccount, err := app.store.BankAccounts.GetByAccountNumber(ctx, payload.AccountNumber)
	if err != nil && err != store.ErrNotFound {
		app.logger.Errorw("check existing bank account", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	var bankAccount *store.BankAccount
	if existingAccount != nil {
		// Update existing account to mark as spam
		updatePayload := store.BankAccountUpdateRequest{
			Classification: &bankAccountPayload.Classification,
			Verified:       &bankAccountPayload.Verified,
			UpdatedBy:      &adminID,
		}
		bankAccount, err = app.store.BankAccounts.Update(ctx, existingAccount.ID, &updatePayload)
		if err != nil {
			app.logger.Errorw("update existing bank account", "error", err)
			app.internalServerError(w, r, err)
			return
		}
	} else {
		// Create new bank account
		bankAccount, err = app.store.BankAccounts.Create(ctx, &bankAccountPayload)
		if err != nil {
			app.logger.Errorw("create bank account", "error", err)
			app.internalServerError(w, r, err)
			return
		}
	}

	// Create blacklist entry with auto-approval
	blacklistPayload := store.BankAccountBlacklistCreateRequest{
		BankID:        bankID,
		CountryCode:   payload.CountryCode,
		AccountType:   payload.AccountType,
		AccountNumber: payload.AccountNumber,
		UserID:        userID,
		Reason:        payload.Reason,
		Description:   payload.Description,
		CreatedBy:     &adminID,
	}

	// Create blacklist entry
	blacklist, err := app.store.BankAccountBlacklists.Create(ctx, &blacklistPayload)
	if err != nil {
		app.logger.Errorw("create bank account blacklist admin", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	// Auto-approve the blacklist entry (status = 1 means approved)
	err = app.store.BankAccountBlacklists.AcceptSpam(ctx, payload.AccountNumber, 1, &adminID)
	if err != nil {
		app.logger.Errorw("auto-approve blacklist entry", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	// Fetch the updated blacklist entry to return with approval info
	// Since we don't have a GetByID method, we'll return the original entry
	// but note that it should have been approved
	blacklist.Status = 1

	app.logger.Infow("admin created and approved bank blacklist",
		"account_number", payload.AccountNumber,
		"bank_account_id", bankAccount.ID,
		"blacklist_id", blacklist.ID,
		"admin_id", adminID)

	if err := app.jsonResponse(w, http.StatusCreated, blacklist); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}
