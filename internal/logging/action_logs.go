package logging

import (
	"time"

	"github.com/google/uuid"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/consts"
)

type ActionLog struct {
	Service    string     `json:"service"`
	Action     string     `json:"action"`
	UserID     uuid.UUID  `json:"userId"`
	ActionTime time.Time  `json:"actionTime"`
	Details    LogPayload `json:"details,omitempty"`
	Status     string     `json:"status"`
}

type LogPayload struct {
	Request  any `json:"request"`
	Response any `json:"response"`
}

func NewActionLog(action string, userID uuid.UUID, timestamp time.Time, statusCode int, response any) ActionLog {
	return ActionLog{
		Service:    consts.SERVICE_NAME,
		Action:     action,
		UserID:     userID,
		ActionTime: timestamp,
		Status:     getStatusFromCode(statusCode),
		Details: LogPayload{
			Request:  nil,
			Response: response,
		},
	}
}

func getStatusFromCode(code int) string {
	if code >= 200 && code < 400 {
		return "SUCCESS"
	}
	return "FAIL"
}
