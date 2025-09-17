package main

// import (
// 	"errors"
// 	"fmt"
// 	"net/http"

// 	"github.com/google/uuid"
// 	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"
// )

// type SubmitNotSpamFeedbackPayload struct {
// 	Reason      string `json:"reason" validate:"required,oneof=changed_owner legit_service misunderstanding"`
// 	Description string `json:"description" validate:"max=1000"`
// }

// // SubmitNotSpamFeedback godoc
// //
// //	@Summary		Submit not-spam feedback
// //	@Description	Mark a phone number as not spam with reason and details
// //	@Tags			notSpamFeedback
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone	path		string							true	"Phone Number"
// //	@Param			payload	body		SubmitNotSpamFeedbackPayload	true	"Not spam feedback payload"
// //	@Success		201		{object}	store.PhoneNotSpamFeedback
// //	@Security		UserIDHeader
// //	@Router			/v1/phone-numbers/{phone}/not-spam-feedback [post]
// func (app *application) submitNotSpamFeedbackHandler(w http.ResponseWriter, r *http.Request) {
// 	phone, err := app.getNormalizedPhoneFromPath(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	var payload SubmitNotSpamFeedbackPayload
// 	if err := readJSON(w, r, &payload); err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	if err := Validate.Struct(payload); err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	userID := getUserIdFromContext(r)

// 	ctx := r.Context()

// 	// Delete existing report by this user for this phone (if any)
// 	if err := app.store.PhoneReports.DeleteByPhoneAndUser(ctx, phone, userID); err != nil {
// 		app.internalServerError(w, r, fmt.Errorf("failed to delete existing phone report: %w", err))
// 		return
// 	}

// 	feedback := &store.PhoneNotSpamFeedback{
// 		ID:          uuid.New(),
// 		Phone:       phone,
// 		Reason:      payload.Reason,
// 		Description: payload.Description,
// 		UserID:      userID,
// 	}

// 	if err := app.store.PhoneNotSpamFeedbacks.Create(ctx, feedback); err != nil {
// 		switch {
// 		case errors.Is(err, store.ErrDuplicateNotSpamFeedback):
// 			app.badRequestResponse(w, r, err)
// 		default:
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	app.queueSpamScoreRecompute(phone)

// 	if err := app.jsonResponse(w, http.StatusCreated, feedback); err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}
// }

// // GetNotSpamFeedback godoc
// //
// //	@Summary		Fetch phone not spam feedback
// //	@Description	Fetches all not spam feedback for a given phone number
// //	@Tags			notSpamFeedback
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone		path	string	true	"Phone Number"
// //	@Param			page		query	int		false	"Page"
// //	@Param			pageSize	query	int		false	"PageSize"
// //	@Success		200			{array}	store.PhoneNotSpamFeedback
// //	@Security		UserIDHeader
// //	@Router			/v1/phone-numbers/{phone}/not-spam-feedback [get]
// func (app *application) getNotSpamFeedbackHandler(w http.ResponseWriter, r *http.Request) {
// 	phone, err := app.getNormalizedPhoneFromPath(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	pg := store.PaginatedQuery{
// 		PageSize: 20,
// 		Page:     1,
// 	}

// 	pg, err = pg.Parse(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	if err := Validate.Struct(pg); err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	ctx := r.Context()

// 	reports, metadata, err := app.store.PhoneNotSpamFeedbacks.GetByPhoneNumber(ctx, phone, pg)
// 	if err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}

// 	if err := app.jsonResponseWithMetadata(w, http.StatusOK, reports, metadata); err != nil {
// 		app.internalServerError(w, r, err)
// 	}
// }

// // GetMyNotSpamFeedback godoc
// //
// //	@Summary		Get current user's not-spam feedback
// //	@Description	Retrieves the not-spam feedback submitted by the authenticated user for a given phone number.
// //	@Tags			notSpamFeedback
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone	path		string	true	"Phone Number (E.164 format)"
// //	@Success		200		{object}	store.PhoneNotSpamFeedback
// //	@Security		UserIDHeader
// //	@Router			/v1/phone-numbers/{phone}/not-spam-feedback/me [get]
// func (app *application) getMyNotSpamFeedbackHandler(w http.ResponseWriter, r *http.Request) {
// 	phone, err := app.getNormalizedPhoneFromPath(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}
// 	userID := getUserIdFromContext(r)

// 	feedback, err := app.store.PhoneNotSpamFeedbacks.GetByPhoneAndUser(r.Context(), phone, userID)
// 	if err != nil {
// 		switch {
// 		case errors.Is(err, store.ErrNotFound):
// 			app.logger.Warnw("not found", "method", r.Method, "path", r.URL.Path, "error", err.Error())
// 		default:
// 			app.internalServerError(w, r, err)
// 			return
// 		}
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, feedback); err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}
// }
