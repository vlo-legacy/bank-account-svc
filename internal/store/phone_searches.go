package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type PhoneSearch struct {
	ID             uuid.UUID `json:"id"`
	Phone          string    `json:"phone"`
	SearcherUserID uuid.UUID `json:"searcher_user_id"`
	SearchedAt     time.Time `json:"searched_at"`
}

type PhoneSearchStore struct {
	db *sql.DB
}

func (s *PhoneSearchStore) Upsert(ctx context.Context, search *PhoneSearch) error {
	query := `
		INSERT INTO phone_searches (id, phone, searcher_user_id, searched_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (phone, searcher_user_id)
		DO UPDATE SET searched_at = GREATEST(phone_searches.searched_at, EXCLUDED.searched_at)
	`
	_, err := s.db.ExecContext(ctx, query, search.ID, search.Phone, search.SearcherUserID, search.SearchedAt)
	return err
}
