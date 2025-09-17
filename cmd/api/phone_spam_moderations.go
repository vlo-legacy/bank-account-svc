package main

// import (
// 	"context"
// 	"encoding/json"
// 	"net/http"
// 	"time"

// 	"github.com/google/uuid"
// 	"github.com/segmentio/kafka-go"
// 	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/consts"
// 	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"
// )

// type CreateModerationPayload struct {
// 	Label string  `json:"label" validate:"required,oneof=NORMAL WARNING SPAM UNKNOWN SCAM"`
// 	Note  *string `json:"note,omitempty" validate:"omitempty,max=1000"`
// }

// // SubmitManualModeration godoc
// //
// //	@Summary		Submit a manual moderation decision
// //	@Description	Manually mark a phone number as spam or not spam (CMS - moderator only)
// //	@Tags			cms
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone	path		string					true	"Phone Number"
// //	@Param			payload	body		CreateModerationPayload	true	"Moderation decision payload"
// //	@Success		201		{object}	any
// //	@Security		UserIDHeader
// //	@Router			/v1/cms/phone-numbers/{phone}/moderations [post]
// func (app *application) submitManualModerationHandler(w http.ResponseWriter, r *http.Request) {
// 	phone, err := app.getNormalizedPhoneFromPath(r)
// 	if err != nil {
// 		app.badRequestResponse(w, r, err)
// 		return
// 	}

// 	var payload CreateModerationPayload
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

// 	moderation := &store.SpamModeration{
// 		ID:          uuid.New(),
// 		Phone:       phone,
// 		Label:       payload.Label,
// 		Note:        payload.Note,
// 		ModeratorID: userID,
// 		CreatedAt:   time.Now(),
// 	}

// 	if err := app.store.SpamModerations.Create(ctx, moderation); err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}

// 	app.background(func() {
// 		app.emitManualLabel(moderation)
// 	})

// 	if err := app.jsonResponse(w, http.StatusCreated, moderation); err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}
// }

// // GetManualModerations godoc
// //
// //	@Summary		Fetch manual spam moderation history
// //	@Description	Fetches all manual spam moderation actions for a given phone number (CMS - moderator only)
// //	@Tags			cms
// //	@Accept			json
// //	@Produce		json
// //	@Param			phone		path	string	true	"Phone Number"
// //	@Param			page		query	int		false	"Page"
// //	@Param			pageSize	query	int		false	"PageSize"
// //	@Success		200			{array}	store.SpamModeration
// //	@Security		UserIDHeader
// //	@Router			/v1/cms/phone-numbers/{phone}/moderations [get]
// func (app *application) getManualModerationHandler(w http.ResponseWriter, r *http.Request) {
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

// 	moderations, metadata, err := app.store.SpamModerations.GetByPhoneNumber(ctx, phone, pg)
// 	if err != nil {
// 		app.internalServerError(w, r, err)
// 		return
// 	}

// 	if err := app.jsonResponseWithMetadata(w, http.StatusOK, moderations, metadata); err != nil {
// 		app.internalServerError(w, r, err)
// 	}
// }

// func (app *application) emitManualLabel(moderation *store.SpamModeration) {
// 	bgCtx := context.Background()

// 	spamScore, err := app.store.PhoneSpamScore.GetByPhoneNumber(bgCtx, moderation.Phone)
// 	if err != nil {
// 		app.logger.Error("Failed to get spam score in background task", "err", err, "phone", moderation.Phone)
// 		return
// 	}

// 	evt := map[string]any{
// 		"phoneNumber":    moderation.Phone,
// 		"spamScore":      spamScore.Score,
// 		"classification": moderation.Label,
// 		"updatedAt":      spamScore.UpdatedAt,
// 	}

// 	b, err := json.Marshal(evt)
// 	if err != nil {
// 		app.logger.Error("Failed to marshal classification event", "err", err, "event", evt)
// 		return
// 	}

// 	err = app.kafkaWriter.WriteMessages(bgCtx, kafka.Message{
// 		Key:   []byte(moderation.Phone),
// 		Value: b,
// 		Topic: consts.PHONE_CLASSIFICATION_CHANGED_TOPIC,
// 	})
// 	if err != nil {
// 		app.logger.Error("Failed to publish kafka message", "err", err, "topic", consts.PHONE_CLASSIFICATION_CHANGED_TOPIC)
// 	}
// }
