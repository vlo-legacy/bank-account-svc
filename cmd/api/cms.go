package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AcceptSpamRequestBody struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

// BankFormDataRequest represents the form data structure for creating a bank
type BankFormDataRequest struct {
	DataBank string                `form:"dataBank" validate:"required"`
	IconFile *multipart.FileHeader `form:"iconFile"`
}

// BankRequest represents the parsed bank data from JSON
type BankRequest struct {
	Name        string  `json:"name" validate:"required,max=255"`
	Code        string  `json:"code" validate:"required,max=10"`
	SwiftCode   *string `json:"swiftCode,omitempty" validate:"omitempty,max=11"`
	Status      string  `json:"status" validate:"required,oneof=ACTIVE INACTIVE"`
	Description *string `json:"description,omitempty" validate:"omitempty,max=1000"`
}

// BankResponse represents the response structure for bank operations
type BankResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	SwiftCode   *string   `json:"swiftCode,omitempty"`
	ImageURL    *string   `json:"imageUrl,omitempty"`
	Description *string   `json:"description,omitempty"`
	Status      int       `json:"status"`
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
//	@Param			size			query		int		false	"Page size"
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

// GetBankCms godoc
//
//	@Summary		Get bank by admin
//	@Description	Get a bank by admin
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	store.Bank
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank [get]
//	@Param			keyword	query	string	false	"Keyword to filter by"
//	@Param			page	query	int		false	"Page number"
//	@Param			size	query	int		false	"Page size"
func (app *application) getBankCmsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	keyword := r.URL.Query().Get("keyword")

	pg := store.PaginatedQuery{
		PageSize: 10,
		Page:     1,
	}

	pg, err := pg.Parse(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	banks, metadata, err := app.store.Banks.GetList(ctx, &keyword, pg)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, banks, metadata); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// createBankCmsHandler godoc
//
//	@Summary		Create new bank
//	@Description	Create a new bank using form data with 2 fields: dataBank (JSON string containing bank information) and iconFile (Bank icon file - optional). Example dataBank JSON: {"name":"Vietcombank","code":"VCB","swiftCode":"BFTVVNVX","status":"ACTIVE"}
//	@Tags			cms
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			dataBank	formData	string	true	"JSON string containing bank information"
//	@Param			iconFile	formData	file	false	"Bank icon file (optional)"
//	@Success		201			{object}	BankResponse
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank [post]
func (app *application) createBankCmsHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form (10MB max)
	err := r.ParseMultipartForm(10 << 20)
	if err != nil {
		app.logger.Errorw("Error parsing multipart form", "error", err)
		app.badRequestResponse(w, r, fmt.Errorf("error parsing form data: %w", err))
		return
	}

	// Extract form values
	dataBank := r.FormValue("dataBank")
	var iconFile *multipart.FileHeader
	if files := r.MultipartForm.File["iconFile"]; len(files) > 0 {
		iconFile = files[0]
	}

	formData := BankFormDataRequest{
		DataBank: dataBank,
		IconFile: iconFile,
	}

	app.logger.Infow("Request POST /v1/cms/bank", "dataBank", formData.DataBank, "hasFile", iconFile != nil)

	// Parse and validate bank request
	bankRequest, err := parseAndValidateBankRequest(formData)
	if err != nil {
		app.logger.Warnw("Bank request validation failed", "error", err)
		app.badRequestResponse(w, r, err)
		return
	}

	ctx := r.Context()
	adminID := getUserIdFromContext(r)

	// Check if bank with the same code already exists
	existingBank, err := app.store.Banks.GetByCode(ctx, bankRequest.Code)
	if err != nil && err != store.ErrNotFound {
		app.logger.Errorw("Error checking existing bank", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if existingBank != nil {
		app.logger.Warnw("Bank with code already exists", "code", bankRequest.Code)
		app.conflictResponse(w, r, fmt.Errorf("bank with code '%s' already exists", bankRequest.Code))
		return
	}

	// Upload icon file if provided
	var imageURL *string
	if iconFile != nil {
		file, err := iconFile.Open()
		if err != nil {
			app.logger.Errorw("Error opening icon file", "error", err)
			app.badRequestResponse(w, r, err)
			return
		}
		defer file.Close()

		filePath, err := app.minioService.SaveFile(ctx, file, "bank", iconFile.Filename, iconFile.Size, iconFile.Header.Get("Content-Type"))
		if err != nil {
			app.logger.Errorw("Error uploading bank icon", "error", err)
			app.badRequestResponse(w, r, err)
			return
		}
		imageURL = &filePath
	}

	// Convert status string to int (ACTIVE=1, INACTIVE=0)
	status := 0
	if strings.ToUpper(bankRequest.Status) == "ACTIVE" {
		status = 1
	}

	// Create bank in database
	createReq := &store.BankCreateRequest{
		Name:        bankRequest.Name,
		Code:        bankRequest.Code,
		SwiftCode:   bankRequest.SwiftCode,
		ImageURL:    imageURL,
		Status:      status,
		CreatedBy:   &adminID,
		Description: bankRequest.Description,
	}

	bank, err := app.store.Banks.Create(ctx, createReq)
	if err != nil {
		app.logger.Errorw("Error creating bank", "error", err)
		if err == store.ErrConflict {
			app.conflictResponse(w, r, fmt.Errorf("bank with code '%s' already exists", bankRequest.Code))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	// Convert to response format
	response := convertBankToResponse(bank)
	app.logger.Infow("Response POST /v1/cms/bank", "response", response)

	// Return success response
	if err := app.jsonResponse(w, http.StatusCreated, response); err != nil {
		app.logger.Errorw("Error sending JSON response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// parseAndValidateBankRequest parses the JSON string from form data and validates it
func parseAndValidateBankRequest(formData BankFormDataRequest) (*BankRequest, error) {
	if strings.TrimSpace(formData.DataBank) == "" {
		return nil, errors.New("dataBank field is required")
	}

	var bankRequest BankRequest
	if err := json.Unmarshal([]byte(formData.DataBank), &bankRequest); err != nil {
		return nil, fmt.Errorf("invalid JSON format in dataBank: %w", err)
	}

	// Validate the parsed request
	if err := Validate.Struct(bankRequest); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	return &bankRequest, nil
}

// updateBankCmsHandler godoc
//
//	@Summary		Update bank
//	@Description	Update an existing bank using form data with 2 fields: dataBank (JSON string containing bank information) and iconFile (Bank icon file - optional). Example dataBank JSON: {"name":"Updated Name","code":"VCB","swiftCode":"NEWSWIFT","status":"ACTIVE"}
//	@Tags			cms
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			id			path		string	true	"Bank ID (UUID)"
//	@Param			dataBank	formData	string	true	"JSON string containing bank information"
//	@Param			iconFile	formData	file	false	"Bank icon file (optional)"
//	@Success		200			{object}	BankResponse
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank/{id} [put]
func (app *application) updateBankCmsHandler(w http.ResponseWriter, r *http.Request) {
	// Extract bank ID from URL path
	strID := chi.URLParam(r, "id")
	if strID == "" {
		app.badRequestResponse(w, r, errors.New("bank ID is required"))
		return
	}

	bankID, err := uuid.Parse(strID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID format"))
		return
	}

	// Parse multipart form (10MB max)
	err = r.ParseMultipartForm(10 << 20)
	if err != nil {
		app.logger.Errorw("Error parsing multipart form", "error", err)
		app.badRequestResponse(w, r, fmt.Errorf("error parsing form data: %w", err))
		return
	}

	// Extract form values
	dataBank := r.FormValue("dataBank")
	var iconFile *multipart.FileHeader
	if files := r.MultipartForm.File["iconFile"]; len(files) > 0 {
		iconFile = files[0]
	}

	formData := BankFormDataRequest{
		DataBank: dataBank,
		IconFile: iconFile,
	}

	app.logger.Infow("Request PUT /v1/cms/bank/{id}", "id", bankID, "dataBank", formData.DataBank, "hasFile", iconFile != nil)

	// Parse and validate bank request
	bankRequest, err := parseAndValidateBankRequest(formData)
	if err != nil {
		app.logger.Warnw("Bank request validation failed", "error", err)
		app.badRequestResponse(w, r, err)
		return
	}

	ctx := r.Context()
	adminID := getUserIdFromContext(r)

	// Check if bank exists
	existingBank, err := app.store.Banks.GetByID(ctx, bankID)
	if err != nil {
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		app.logger.Errorw("Error getting existing bank", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	// Check if another bank with the same code exists (if code is being changed)
	if bankRequest.Code != existingBank.Code {
		conflictBank, err := app.store.Banks.GetByCode(ctx, bankRequest.Code)
		if err != nil && err != store.ErrNotFound {
			app.logger.Errorw("Error checking existing bank code", "error", err)
			app.internalServerError(w, r, err)
			return
		}
		if conflictBank != nil {
			app.logger.Warnw("Bank with code already exists", "code", bankRequest.Code)
			app.conflictResponse(w, r, fmt.Errorf("bank with code '%s' already exists", bankRequest.Code))
			return
		}
	}

	// Upload new icon file if provided
	var imageURL *string
	if iconFile != nil {
		file, err := iconFile.Open()
		if err != nil {
			app.logger.Errorw("Error opening icon file", "error", err)
			app.badRequestResponse(w, r, err)
			return
		}
		defer file.Close()

		filePath, err := app.minioService.SaveFile(ctx, file, "bank", iconFile.Filename, iconFile.Size, iconFile.Header.Get("Content-Type"))
		if err != nil {
			app.logger.Errorw("Error uploading bank icon", "error", err)
			app.badRequestResponse(w, r, err)
			return
		}
		imageURL = &filePath
	}

	// Convert status string to int (ACTIVE=1, INACTIVE=0)
	status := 0
	if strings.ToUpper(bankRequest.Status) == "ACTIVE" {
		status = 1
	}

	// Prepare update request
	updateReq := &store.BankUpdateRequest{
		Name:        &bankRequest.Name,
		Code:        &bankRequest.Code,
		SwiftCode:   bankRequest.SwiftCode,
		Status:      &status,
		UpdatedBy:   &adminID,
		Description: bankRequest.Description,
	}

	// Only update image URL if a new file was uploaded
	if imageURL != nil {
		updateReq.ImageURL = imageURL
	}

	// Update bank in database
	updatedBank, err := app.store.Banks.Update(ctx, bankID, updateReq)
	if err != nil {
		app.logger.Errorw("Error updating bank", "error", err)
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		if err == store.ErrConflict {
			app.conflictResponse(w, r, fmt.Errorf("bank with code '%s' already exists", bankRequest.Code))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	// Convert to response format
	response := convertBankToResponse(updatedBank)
	app.logger.Infow("Response PUT /v1/cms/bank/{id}", "id", bankID, "response", response)

	// Return success response
	if err := app.jsonResponse(w, http.StatusOK, response); err != nil {
		app.logger.Errorw("Error sending JSON response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// deleteBankCmsHandler godoc
//
//	@Summary		Delete bank
//	@Description	Delete an existing bank by ID and its associated image file
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			id	path	string	true	"Bank ID (UUID)"
//	@Success		204	"No Content"
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank/{id} [delete]
func (app *application) deleteBankCmsHandler(w http.ResponseWriter, r *http.Request) {
	// Extract bank ID from URL path
	strID := chi.URLParam(r, "id")
	if strID == "" {
		app.badRequestResponse(w, r, errors.New("bank ID is required"))
		return
	}

	bankID, err := uuid.Parse(strID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID format"))
		return
	}

	ctx := r.Context()
	app.logger.Infow("Request DELETE /v1/cms/bank/{id}", "id", bankID)

	// Get bank details to check if it has an image
	bank, err := app.store.Banks.GetByID(ctx, bankID)
	if err != nil {
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		app.logger.Errorw("Error getting bank", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	// Delete bank image from MinIO if exists
	if bank.ImageURL != nil && *bank.ImageURL != "" {
		app.logger.Infow("Deleting bank image from MinIO", "id", bankID, "imageURL", *bank.ImageURL)

		if err := app.minioService.DeleteFile(ctx, *bank.ImageURL); err != nil {
			// Log error but continue with bank deletion
			// We don't want to fail bank deletion if image deletion fails
			app.logger.Warnw("Failed to delete bank image from MinIO", "id", bankID, "imageURL", *bank.ImageURL, "error", err)
		} else {
			app.logger.Infow("Bank image deleted successfully from MinIO", "id", bankID, "imageURL", *bank.ImageURL)
		}
	}

	// Delete bank from database
	err = app.store.Banks.Delete(ctx, bankID)
	if err != nil {
		app.logger.Errorw("Error deleting bank", "error", err)
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	app.logger.Infow("Response DELETE /v1/cms/bank/{id}", "id", bankID, "status", "deleted")

	// Return success response with no content
	w.WriteHeader(http.StatusNoContent)
}

// updateBankStatusCmsHandler godoc
//
//	@Summary		Toggle bank status
//	@Description	Toggle the status of an existing bank (ACTIVE -> INACTIVE, INACTIVE -> ACTIVE)
//	@Tags			cms
//	@Accept			json
//	@Produce		json
//	@Param			id	path		string	true	"Bank ID (UUID)"
//	@Success		200	{object}	BankResponse
//	@Security		UserIDHeader
//	@Router			/v1/cms/bank/{id}/status [patch]
func (app *application) updateBankStatusCmsHandler(w http.ResponseWriter, r *http.Request) {
	// Extract bank ID from URL path
	strID := chi.URLParam(r, "id")
	if strID == "" {
		app.badRequestResponse(w, r, errors.New("bank ID is required"))
		return
	}

	bankID, err := uuid.Parse(strID)
	if err != nil {
		app.badRequestResponse(w, r, errors.New("invalid bank ID format"))
		return
	}

	ctx := r.Context()
	adminID := getUserIdFromContext(r)

	app.logger.Infow("Request PATCH /v1/cms/bank/{id}/status", "id", bankID, "action", "toggle_status")

	// Get current bank to check current status
	currentBank, err := app.store.Banks.GetByID(ctx, bankID)
	if err != nil {
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		app.logger.Errorw("Error getting bank", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	// Toggle status: 1 (ACTIVE) -> 0 (INACTIVE), 0 (INACTIVE) -> 1 (ACTIVE)
	newStatus := 1 - currentBank.Status

	app.logger.Infow("Toggling bank status", "id", bankID, "current_status", currentBank.Status, "new_status", newStatus)

	// Prepare update request - only updating status
	updateReq := &store.BankUpdateRequest{
		Status:    &newStatus,
		UpdatedBy: &adminID,
	}

	// Update bank status in database
	updatedBank, err := app.store.Banks.Update(ctx, bankID, updateReq)
	if err != nil {
		app.logger.Errorw("Error updating bank status", "error", err)
		if err == store.ErrNotFound {
			app.notFoundResponse(w, r, errors.New("bank not found"))
			return
		}
		app.internalServerError(w, r, err)
		return
	}

	// Convert to response format
	response := convertBankToResponse(updatedBank)
	app.logger.Infow("Response PATCH /v1/cms/bank/{id}/status", "id", bankID, "response", response)

	// Return success response
	if err := app.jsonResponse(w, http.StatusOK, response); err != nil {
		app.logger.Errorw("Error sending JSON response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}

// convertBankToResponse converts a store.Bank to BankResponse
func convertBankToResponse(bank *store.Bank) *BankResponse {
	status := 0
	if bank.Status == 1 {
		status = 1
	}

	return &BankResponse{
		ID:          bank.ID,
		Name:        bank.Name,
		Code:        bank.Code,
		SwiftCode:   bank.SwiftCode,
		ImageURL:    bank.ImageURL,
		Description: bank.Description,
		Status:      status,
	}
}
