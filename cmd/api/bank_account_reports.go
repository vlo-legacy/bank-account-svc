package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"
)

// CreateBankAccountBlacklistSimpleRequest represents the request structure for creating a bank account blacklist without evidence
type CreateBankAccountBlacklistSimpleRequest struct {
	BankID        string  `json:"bank_id" validate:"required,uuid"`
	CountryCode   string  `json:"country_code" validate:"required,max=10"`
	AccountType   *string `json:"account_type" validate:"omitempty,oneof=0 1 2" default:"0"`
	AccountName   string  `json:"account_name" validate:"omitempty,max=255"`
	AccountNumber string  `json:"account_number" validate:"required,max=100"`
	Description   string  `json:"description,omitempty" validate:"omitempty,max=1000"`
}

type GetBankAccountBlacklistParams struct {
	AccountNumber *string `json:"account_number" validate:"omitempty,max=100"`
	Status        *int    `json:"status" validate:"omitempty,oneof=0 1"`
}

const (
	ACCOUNT_TYPE_PERSONAL = iota
	ACCOUNT_TYPE_BUSINESS
	ACCOUNT_TYPE_UNKNOWN
)

const (
	CLASSIFICATION_NORMAL = iota
	CLASSIFICATION_SPAM
	CLASSIFICATION_SCAM
	CLASSIFICATION_WARNING
	CLASSIFICATION_ETC
)

func (app *application) createBankAccountBlacklistHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form (32MB max)
	err := r.ParseMultipartForm(32 << 20)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Extract form values
	bankIDStr := r.FormValue("bank_id")
	countryCode := r.FormValue("country_code")
	accountType := r.FormValue("account_type")
	accountNumber := r.FormValue("account_number")
	description := r.FormValue("description")

	// Validate required fields
	if bankIDStr == "" || countryCode == "" || accountNumber == "" {
		app.badRequestResponse(w, r, errors.New("missing required fields: bank_id, country_code, account_type, account_number"))
		return
	}

	accountTypeInt, err := strconv.Atoi(accountType)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid account_type format"))
		return
	}

	// Parse bank_id as UUID
	bankID, err := uuid.Parse(bankIDStr)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank_id format"))
		return
	}

	userID := getUserIdFromContext(r)
	ctx := r.Context()

	// Handle file uploads if provided
	var reasonFilenames []string
	if files := r.MultipartForm.File["evidence_images"]; len(files) > 0 {
		// Validate image files
		for _, fileHeader := range files {
			if !isValidImageFile(fileHeader.Filename) {
				app.badRequestResponse(w, r, errors.New("only image files (jpg, jpeg, png, gif) are allowed"))
				return
			}

			// Check file size (max 10MB per file)
			if fileHeader.Size > 10<<20 {
				app.badRequestResponse(w, r, errors.New("file size too large, maximum 10MB per file"))
				return
			}
		}

		// Upload files to minio
		filenames, err := app.uploadMultipleFilesToMinioSingleRequest(ctx, files, userID.String(), accountNumber)
		if err != nil {
			app.internalServerError(w, r, err)
			return
		}
		reasonFilenames = filenames
	}

	// Prepare payload
	payload := store.BankAccountBlacklistCreateRequest{
		BankID:        bankID,
		CountryCode:   countryCode,
		AccountType:   accountTypeInt,
		AccountNumber: accountNumber,
		UserID:        userID,
		CreatedBy:     &userID,
	}

	// Set description if provided
	if description != "" {
		payload.Description = &description
	}

	// Set evidence as JSON array of filenames if files were uploaded
	if len(reasonFilenames) > 0 {
		evidenceJSON, err := json.Marshal(reasonFilenames)
		if err != nil {
			app.internalServerError(w, r, err)
			return
		}
		evidenceStr := string(evidenceJSON)
		payload.Evidence = &evidenceStr
	}

	// Validate payload
	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Create blacklist entry
	blacklist, err := app.store.BankAccountBlacklists.Create(ctx, &payload)
	if err != nil {
		app.logger.Errorw("create bank account blacklist", "error", err)
		// Check if it's a duplicate report error
		if errors.Is(err, store.ErrConflict) {
			app.badRequestResponse(w, r, errors.New("you have already reported this account number for this bank"))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusCreated, blacklist); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// CreateBankAccountBlacklistSimple godoc
//
//	@Summary		Create bank account blacklist (simplified)
//	@Description	Create a new bank account blacklist entry without evidence
//	@Tags			bank-account
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateBankAccountBlacklistSimpleRequest	true	"Bank account blacklist payload"
//	@Success		201		{object}	store.BankAccountBlacklist
//	@Security		UserIDHeader
//	@Router			/v1/bank-account/simple [post]
func (app *application) createBankAccountBlacklistSimpleHandler(w http.ResponseWriter, r *http.Request) {
	var payload CreateBankAccountBlacklistSimpleRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Validate payload
	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Parse bank_id as UUID
	bankID, err := uuid.Parse(payload.BankID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank_id format"))
		return
	}

	accountTypeInt := ACCOUNT_TYPE_PERSONAL
	if payload.AccountType != nil {
		accountTypeInt, err = strconv.Atoi(*payload.AccountType)
		if err != nil {
			app.badRequestResponse(w, r, errors.New("invalid account_type format"))
			return
		}
	}

	userID := getUserIdFromContext(r)
	ctx := r.Context()

	// Prepare store payload
	storePayload := store.BankAccountBlacklistCreateRequest{
		BankID:        bankID,
		CountryCode:   payload.CountryCode,
		AccountType:   accountTypeInt,
		AccountName:   &payload.AccountName,
		AccountNumber: payload.AccountNumber,
		UserID:        userID,
		CreatedBy:     &userID,
		Description:   &payload.Description,
		// No Evidence field since this is the simple version
	}

	// Create blacklist entry
	blacklist, err := app.store.BankAccountBlacklists.Create(ctx, &storePayload)
	if err != nil {
		app.logger.Errorw("create bank account blacklist simple", "error", err)
		// Check if it's a duplicate report error
		if errors.Is(err, store.ErrConflict) {
			app.badRequestResponse(w, r, errors.New("you have already reported this account number for this bank"))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	app.logger.Infow("create bank account blacklist simple", "blacklist", blacklist)

	existsBankAccount, err := app.store.BankAccounts.Exists(ctx, payload.AccountNumber, bankID)
	if err != nil {
		app.logger.Errorw("check bank account exists", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if !existsBankAccount {
		_, err = app.store.BankAccounts.Create(ctx, &store.BankAccountCreateRequest{
			AccountNumber:  payload.AccountNumber,
			BankID:         bankID,
			CountryCode:    payload.CountryCode,
			AccountName:    payload.AccountName,
			TypeEnum:       ACCOUNT_TYPE_UNKNOWN,
			Classification: CLASSIFICATION_NORMAL,
			Verified:       false,
		})
		if err != nil {
			app.logger.Errorw("create bank account", "error", err)
			app.internalServerError(w, r, err)
			return
		}
	}

	if err := app.jsonResponse(w, http.StatusCreated, blacklist); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// GetBankAccountBlacklist godoc
//
//	@Summary		Get bank account blacklist
//	@Description	Get a bank account blacklist entry
//	@Tags			bank-account
//	@Accept			json
//	@Produce		json
//	@Param			account_number	query		string	false	"Account number to filter by"
//	@Param			status			query		int		false	"Status to filter by (0 or 1)"
//	@Param			page			query		int		false	"Page number"
//	@Param			pageSize		query		int		false	"Page size"
//	@Success		200				{object}	store.BankAccountBlacklist
//	@Security		UserIDHeader
//	@Router			/v1/bank-account [get]
func (app *application) getBankAccountBlacklistHandler(w http.ResponseWriter, r *http.Request) {
	userID := getUserIdFromContext(r)

	// Parse query parameters instead of JSON body for GET request
	query := r.URL.Query()

	params := GetBankAccountBlacklistParams{}

	// Parse account_number
	if accountNumber := query.Get("account_number"); accountNumber != "" {
		params.AccountNumber = &accountNumber
	}

	// Parse status
	if statusStr := query.Get("status"); statusStr != "" {
		switch statusStr {
		case "0":
			status := 0
			params.Status = &status
		case "1":
			status := 1
			params.Status = &status
		default:
			app.badRequestResponse(w, r, errors.New("invalid status value, must be 0 or 1"))
			return
		}
	}

	// Validate payload
	if err := Validate.Struct(params); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	pg := store.PaginatedQuery{
		PageSize: 20,
		Page:     1,
	}

	pg, err := pg.Parse(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	ctx := r.Context()

	blacklist, metadata, err := app.store.BankAccountBlacklists.GetList(ctx, &userID, params.AccountNumber, params.Status, pg)
	if err != nil {
		app.logger.Errorw("get bank account blacklist", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, blacklist, metadata); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// GetBankAccountBlacklistById godoc
//
//	@Summary		Get bank account blacklist by account number
//	@Description	Get a bank account blacklist entry by account number
//	@Tags			bank-account
//	@Accept			json
//	@Produce		json
//	@Param			accountNumber	query		string	true	"Bank account blacklist"
//	@Param			bankId			query		string	false	"Bank ID (UUID)"
//	@Param			bankCode		query		string	false	"Bank Code"
//	@Success		200				{object}	store.BankAccountBlacklist
//	@Security		UserIDHeader
//	@Router			/v1/bank-account/count [get]
func (app *application) getCountHandler(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.URL.Query().Get("accountNumber")
	bankIdStr := r.URL.Query().Get("bankId")
	bankCodePtr := r.URL.Query().Get("bankCode")
	if accountNumber == "" {
		app.badRequestResponse(w, r, errors.New("invalid account number format"))
		return
	}

	if bankIdStr == "" && bankCodePtr == "" {
		app.badRequestResponse(w, r, errors.New("bankId or bankCode query parameter is required"))
		return
	}

	var bankID *uuid.UUID
	if bankIdStr != "" {
		bankParsed, err := uuid.Parse(bankIdStr)
		bankID = &bankParsed
		if err != nil {
			app.badRequestResponse(w, r, errors.New("invalid bankId format"))
			return
		}
	}

	var bankCode *string
	if bankCodePtr != "" {
		bankCode = &bankCodePtr
	}

	ctx := r.Context()

	count, err := app.store.BankAccountBlacklists.CountReportByAccountNumber(ctx, bankID, accountNumber, bankCode)
	if err != nil {
		app.logger.Errorw("count report by account number", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, count); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// GetBankAccountReport godoc
//
//	@Summary		Get bank account report
//	@Description	Get a bank account report
//	@Tags			bank-account
//	@Accept			json
//	@Produce		json
//	@Param			accountNumber	query		string	true	"Bank account"
//	@Param			bankId			query		string	false	"Bank ID (UUID)"
//	@Param			bankCode		query		string	false	"Bank Code"
//	@Param			page			query		int		false	"Page number"
//	@Param			pageSize		query		int		false	"Page size"
//	@Success		200				{object}	[]store.ReportByAccount
//	@Security		UserIDHeader
//	@Router			/v1/bank-account/reports [get]
func (app *application) getReportsHandler(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.URL.Query().Get("accountNumber")
	bankIdStr := r.URL.Query().Get("bankId")
	bankCodePtr := r.URL.Query().Get("bankCode")
	if accountNumber == "" {
		app.badRequestResponse(w, r, errors.New("invalid account number format"))
		return
	}

	if bankIdStr == "" && bankCodePtr == "" {
		app.badRequestResponse(w, r, errors.New("bankId or bankCode query parameter is required"))
		return
	}

	var bankID *uuid.UUID
	if bankIdStr != "" {
		bankParsed, err := uuid.Parse(bankIdStr)
		bankID = &bankParsed
		if err != nil {
			app.badRequestResponse(w, r, errors.New("invalid bankId format"))
			return
		}
	}

	var bankCode *string
	if bankCodePtr != "" {
		bankCode = &bankCodePtr
	}

	ctx := r.Context()

	pg := store.PaginatedQuery{
		PageSize: 20,
		Page:     1,
	}

	pg, err := pg.Parse(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	report, metadata, err := app.store.BankAccountBlacklists.GetByReportByAccount(ctx, bankID, bankCode, accountNumber, pg)
	if err != nil {
		app.logger.Errorw("get bank account blacklist report", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, report, metadata); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// GetBankAccountBlacklistByAccountNumber godoc
//
//	@Summary		Get bank account blacklist by account number
//	@Description	Get a bank account blacklist entry by account number
//	@Tags			bank-account
//	@Accept			json
//	@Produce		json
//	@Param			accountNumber	path		string	true	"Bank account number"
//	@Param			bankId			query		string	false	"Bank ID (UUID)"
//	@Param			bankCode		query		string	false	"Bank Code"
//	@Success		200				{object}	store.BankAccountBlacklistDetail
//	@Security		UserIDHeader
//	@Router			/v1/bank-account/{accountNumber} [get]
func (app *application) getBankAccountBlacklistByAccountNumberHandler(w http.ResponseWriter, r *http.Request) {
	accountNumber := chi.URLParam(r, "accountNumber")
	if accountNumber == "" {
		app.badRequestResponse(w, r, errors.New("accountNumber is required"))
		return
	}

	bankIdStr := r.URL.Query().Get("bankId")
	var bankIDPtr *uuid.UUID
	if bankIdStr != "" {
		bankID, err := uuid.Parse(bankIdStr)
		if err != nil {
			app.badRequestResponse(w, r, errors.New("invalid bankId format"))
			return
		}
		bankIDPtr = &bankID
	}

	bankCode := r.URL.Query().Get("bankCode")
	var bankCodePtr *string
	if bankCode != "" {
		bankCodePtr = &bankCode
	}

	if bankIDPtr == nil && bankCodePtr == nil {
		app.badRequestResponse(w, r, errors.New("bankId or bankCode query parameter is required"))
		return
	}

	ctx := r.Context()

	userID := getUserIdFromContext(r)

	blacklist, err := app.store.BankAccountBlacklists.GetByID(ctx, userID, accountNumber, bankIDPtr, bankCodePtr)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		app.logger.Errorw("get bank account blacklist by account number", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, blacklist); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// isValidImageFile checks if the filename has a valid image extension
func isValidImageFile(filename string) bool {
	validExtensions := []string{".jpg", ".jpeg", ".png", ".gif"}
	lowerFilename := strings.ToLower(filename)

	for _, ext := range validExtensions {
		if strings.HasSuffix(lowerFilename, ext) {
			return true
		}
	}
	return false
}
