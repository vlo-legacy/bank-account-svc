package main

// import (
// 	"fmt"
// 	"net/http"
// 	"time"

// 	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"
// )

// // ManualSyncResponse represents the response from manual sync operations
// type ManualSyncResponse struct {
// 	Message      string                `json:"message"`
// 	ProcessedAt  time.Time             `json:"processedAt"`
// 	Phone        string                `json:"phone"`
// 	UpdatedScore *store.PhoneSpamScore `json:"updatedScore"`
// }

// // ManualSyncSinglePhone godoc
// //
// //	@Summary		Manual sync spam score for single phone number
// //	@Description	Manually trigger recomputation of spam score for a specific phone number (CMS - moderator only)
// //	@Tags			cms
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone	path		string	true	"Phone number in E.164 format"
// //	@Success		200		{object}	ManualSyncResponse
// //	@Security		UserIDHeader
// //	@Router			/v1/cms/manual-sync/phone/{phone}/spam-score [put]
// func (app *application) manualSyncSinglePhoneHandler(w http.ResponseWriter, r *http.Request) {
// 	ctx := r.Context()

// 	// Get and validate phone number from URL path
// 	phone, err := app.getNormalizedPhoneFromPath(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	app.logger.Infow("Starting manual sync for single phone", "phone", phone)

// 	// Recompute score for the specific phone number
// 	score, err := app.store.PhoneSpamScore.RecomputeAndUpsert(ctx, phone)
// 	if err != nil {
// 		app.logger.Errorw("Failed to recompute score for phone", "phone", phone, "err", err)
// 		app.internalServerError(w, r, err)
// 		return
// 	}

// 	// Queue spam score recompute event for potential classification changes
// 	app.queueSpamScoreRecompute(phone)

// 	app.logger.Infow("Manual sync completed for single phone",
// 		"phone", phone,
// 		"new_score", score.Score)

// 	response := ManualSyncResponse{
// 		Message:      fmt.Sprintf("Successfully synced spam score for phone number %s", phone),
// 		ProcessedAt:  time.Now(),
// 		Phone:        phone,
// 		UpdatedScore: score,
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, response); err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}
// }
