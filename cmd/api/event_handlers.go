package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"
)

type UserData struct {
	ID       string  `json:"id" validate:"required,uuid4"`
	FullName string  `json:"full_name" validate:"required"`
	Avatar   *string `json:"avatar" validate:"omitempty"`
	Phone    string  `json:"phone" validate:"required"`
	State    string  `json:"state" validate:"required,oneof=active inactive"`
}

type SyncUsersEventPayload struct {
	Before *UserData `json:"before"`
	After  *UserData `json:"after"`
	Op     string    `json:"op"` // "c", "u", "d"
}

func (app *application) handleSyncUsers(ctx context.Context, m kafka.Message) error {
	var wrapper struct {
		Payload SyncUsersEventPayload `json:"payload"`
	}

	if err := json.Unmarshal(m.Value, &wrapper); err != nil {
		app.logger.Errorf("failed to parse Kafka message: %v", err)
		return err
	}

	// Validate the payload structure (op field is required)
	if err := Validate.Var(wrapper.Payload.Op, "required,oneof=c u d"); err != nil {
		return fmt.Errorf("sync users event validation failed: %w", err)
	}

	// Validate After field only if it's not nil
	if wrapper.Payload.After != nil {
		if err := Validate.Struct(wrapper.Payload.After); err != nil {
			return fmt.Errorf("sync users event validation failed: %w", err)
		}
	}

	switch wrapper.Payload.Op {
	case "c", "u":
		if wrapper.Payload.After == nil {
			app.logger.Warnf("op=%s but after is nil", wrapper.Payload.Op)
			return nil
		}

		afterData := wrapper.Payload.After

		err := app.store.Users.CreateOrUpdate(ctx, &store.User{
			ID:       uuid.MustParse(afterData.ID),
			FullName: afterData.FullName,
			Avatar:   afterData.Avatar,
			Phone:    afterData.Phone,
			State:    afterData.State,
		})
		if err != nil {
			return fmt.Errorf("failed to create or update user: %w", err)
		}
		// else {
		// 	app.logger.Infow("created or updated user", "userID", afterData.ID)
		// }

	case "d":
		if wrapper.Payload.Before == nil {
			app.logger.Warn("op=d but before is nil")
			return nil
		}

		err := app.store.Users.Delete(ctx, uuid.MustParse(wrapper.Payload.Before.ID))
		if err != nil {
			return err
		} else {
			app.logger.Infow("deleted user", "userID", wrapper.Payload.Before.ID)
		}
	}

	return nil
}
