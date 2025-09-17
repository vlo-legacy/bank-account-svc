package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

type AnnoyanceLevelStore struct {
	db *sql.DB
}

func (s *AnnoyanceLevelStore) GetIDByCode(ctx context.Context, code string) (uuid.UUID, error) {
	const query = `
		SELECT id
		FROM annoyance_levels
		WHERE code = $1
	`

	var id uuid.UUID
	err := s.db.QueryRowContext(ctx, query, code).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("get annoyance_level by code: %w", err)
	}

	return id, nil
}
