package main

import (
	"net/http"

	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"
)

// GetBank godoc
//
//	@Summary		Get bank
//	@Description	Get a bank
//	@Tags			bank
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	store.BankActive
//	@Security		UserIDHeader
//	@Router			/v1/bank [get]
//	@Param			page	query	int	false	"Page number"
//	@Param			size	query	int	false	"Page size"
func (app *application) getBankHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	pg := store.PaginatedQuery{
		PageSize: 10,
		Page:     1,
	}

	pg, err := pg.Parse(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	banks, metadata, err := app.store.Banks.GetListActive(ctx, pg)
	if err != nil {
		app.logger.Errorw("get bank", "error", err)
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponseWithMetadata(w, http.StatusOK, banks, metadata); err != nil {
		app.logger.Errorw("json response", "error", err)
		app.internalServerError(w, r, err)
		return
	}
}
