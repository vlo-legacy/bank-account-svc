package main

import (
	"errors"
	"net/http"
	"strconv"

	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AcceptSpamRequestBody struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

// CreateAdminBankBlacklistRequest represents the request structure for CMS admin to create bank blacklist
type CreateAdminBankBlacklistRequest struct {
	BankID         string  `json:"bank_id" validate:"required,uuid"`
	CountryCode    string  `json:"country_code" validate:"required,max=10"`
	AccountType    int     `json:"account_type" validate:"omitempty,oneof=0 1 2" default:"0" description:"0: personal, 1: business, 2: unknown"`
	AccountNumber  string  `json:"account_number" validate:"required,max=100"`
	Classification int     `json:"classification" validate:"omitempty,oneof=0 1 2 3 4" default:"0" description:"0: normal, 1: spam, 2: scam, 3: warning, 4: etc"`
	AccountName    string  `json:"account_name" validate:"required,max=255"`
	Reason         *string `json:"reason,omitempty" validate:"omitempty,max=500"`
	Description    *string `json:"description,omitempty" validate:"omitempty,max=1000"`
}

type UpdateLabelAdminBankBlacklistRequest struct {
	Label  string  `json:"label" validate:"required,oneof=0 1 2 3 4" default:"0" description:"0: normal, 1: spam, 2: scam, 3: warning, 4: etc"`
	Reason *string `json:"reason,omitempty" validate:"omitempty,max=500"`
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
//	@Router			/v1/cms/bank-account/create [post]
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

	adminID := getUserIdFromContext(r)
	ctx := r.Context()

	// First, create or update the bank account
	bankAccountPayload := store.BankAccountCreateRequest{
		AccountNumber:  payload.AccountNumber,
		BankID:         bankID,
		CountryCode:    payload.CountryCode,
		AccountName:    payload.AccountName,
		TypeEnum:       payload.AccountType,
		Classification: payload.Classification,
		Verified:       true, // Admin verified
		CreatedBy:      &adminID,
	}

	// Check if bank account already exists
	existingAccount, err := app.store.BankAccounts.Exists(ctx, payload.AccountNumber, bankID)
	if err != nil && err != store.ErrNotFound {
		app.logger.Errorw("check existing bank account", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if existingAccount {
		app.badRequestResponse(w, r, errors.New("bank account already exists"))
		return
	}

	var bankAccount *store.BankAccount
	bankAccount, err = app.store.BankAccounts.Create(ctx, &bankAccountPayload)
	if err != nil {
		app.logger.Errorw("create bank account", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusCreated, bankAccount); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// GetBankAccountBlacklist godoc
//
//	@Summary		Get bank account blacklist by admin
//	@Description	Get a bank account blacklist entry by admin
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			accountNumber	query		string	false	"Bank account blacklist"
//	@Param			status			query		int		false	"Status (0: pending, 1: approved, 2: rejected)"
//	@Param			page			query		int		false	"Page number"
//	@Param			pageSize		query		int		false	"Page size"
//	@Success		200				{object}	store.BankAccountResponseAdmin
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank-account [get]
func (app *application) getBankAccountBlacklistCmsHandler(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.URL.Query().Get("accountNumber")
	status := r.URL.Query().Get("status")

	if len(status) > 0 && status != "0" && status != "1" && status != "2" {
		app.badRequestResponse(w, r, errors.New("invalid status value, must be 0 or 1 or 2"))
		return
	}

	ctx := r.Context()

	pg := store.PaginatedQuery{
		PageSize: 20,
		Page:     1,
	}

	blacklist, metadata, err := app.store.BankAccounts.GetListByAdmin(ctx, &accountNumber, pg)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, blacklist, metadata); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// UpdateLabelAdminBankBlacklist godoc
//
//	@Summary		Update label of bank account blacklist by admin
//	@Description	Update the label of a bank account blacklist entry by admin
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string									true	"ID (UUID)"
//	@Param			label	body		UpdateLabelAdminBankBlacklistRequest	true	"Label for the bank account blacklist"
//	@Success		200		{object}	nil
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank-account/update-label/{id} [post]
func (app *application) updateLabelAdminBankBlacklistHandler(w http.ResponseWriter, r *http.Request) {
	StrId := chi.URLParam(r, "id")
	if StrId == "" {
		app.badRequestResponse(w, r, errors.New("id is required"))
		return
	}

	rowId, err := uuid.Parse(StrId)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid id format"))
		return
	}

	var payload UpdateLabelAdminBankBlacklistRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	label, err := strconv.Atoi(payload.Label)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid label format"))
		return
	}

	adminID := getUserIdFromContext(r)

	err = app.store.BankAccounts.UpdateLabel(r.Context(), rowId, label, &adminID)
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
