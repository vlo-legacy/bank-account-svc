package main

import (
	"net/http"

	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"

	"github.com/google/uuid"
)

type userKey string

const userCtx userKey = "user"

func getUserFromContext(r *http.Request) *store.User {
	user, _ := r.Context().Value(userCtx).(*store.User)
	return user
}

const userIdCtx userKey = "userId"

func getUserIdFromContext(r *http.Request) uuid.UUID {
	userId, _ := r.Context().Value(userIdCtx).(uuid.UUID)
	return userId
}
