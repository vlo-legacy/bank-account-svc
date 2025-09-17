package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/consts"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/httputils"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/logging"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"

	"github.com/google/uuid"
	instana "github.com/instana/go-sensor"
	"github.com/segmentio/kafka-go"
)

func (app *application) UserContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("X-Identity-Id")
		userId, err := uuid.Parse(authHeader)
		if err != nil {
			app.unauthorizedErrorResponse(w, r, err)
			return
		}

		ctx := r.Context()

		ctx = context.WithValue(ctx, userIdCtx, userId)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) getUser(ctx context.Context, userID uuid.UUID) (*store.User, error) {
	return app.store.Users.GetByID(ctx, userID)
}

func (app *application) WithActionLog(action string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			userID := getUserIdFromContext(r)

			rec := httputils.NewBodyCapturingResponse(w)
			next(rec, r)

			responseBody := parseJSONBody(rec.BodyBytes())

			actionLog := logging.NewActionLog(action, userID, start, rec.StatusCode(), responseBody)

			app.background(func() {
				app.writeActionLogToKafka(actionLog, userID)
			})
		}
	}
}

func (app *application) writeActionLogToKafka(log logging.ActionLog, userID uuid.UUID) {
	msgBytes, err := json.Marshal(log)
	if err != nil {
		app.logger.Errorf("failed to marshal action log: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err = app.kafkaWriter.WriteMessages(ctx, kafka.Message{
		Key:   []byte(userID.String()),
		Value: msgBytes,
		Topic: consts.ACTION_LOG_TOPIC,
	})
	if err != nil {
		app.logger.Errorf("failed to write action log to Kafka: %v", err)
	}
}

func instanaChiMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Sử dụng Instana's built-in HTTP instrumentation
		instana.TracingHandlerFunc(instana.NewSensor("spam-evaluator-svc"), r.URL.Path,
			func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r)
			})(w, r)
	})
}
