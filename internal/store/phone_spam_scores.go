package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

type PhoneSpamScore struct {
	Phone     string    `json:"phone"`
	Score     float64   `json:"score"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type PhoneSpamScoreStore struct {
	db *sql.DB
}

func (s *PhoneSpamScoreStore) GetByPhoneNumber(ctx context.Context, phone string) (*PhoneSpamScore, error) {
	query := `
		SELECT
			phone,
			score,
			updated_at
		FROM phone_spam_scores
		WHERE phone = $1
	`

	row := s.db.QueryRowContext(ctx, query, phone)

	var score PhoneSpamScore
	err := row.Scan(
		&score.Phone,
		&score.Score,
		&score.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &PhoneSpamScore{Phone: phone, Score: 0, UpdatedAt: time.Now()}, nil
		}
		return nil, fmt.Errorf("failed to get spam score for phone %s: %w", phone, err)
	}

	return &score, nil
}

func (s *PhoneSpamScoreStore) RecomputeAndUpsert(ctx context.Context, phone string) (*PhoneSpamScore, error) {
	const (
		weightCall     = 0.005
		weightReport   = 0.10
		weightSearch   = 0.03
		weightFeedback = 0.08

		halfLifeCall     = 1.0
		halfLifeReport   = 30.0
		halfLifeSearch   = 10.0
		halfLifeFeedback = 30.0
	)

	now := time.Now()

	decay := func(t time.Time, halfLife float64) float64 {
		days := now.Sub(t).Hours() / 24
		lambda := math.Ln2 / halfLife
		return math.Exp(-lambda * days)
	}

	type timeCountSource struct {
		key      string
		query    string
		weight   float64
		halfLife float64
	}

	type timeOnlySource struct {
		key      string
		query    string
		weight   float64
		halfLife float64
	}

	metadata := make(map[string]float64)
	var totalScore float64

	// Pre-aggregated call volume
	callSource := timeCountSource{
		key:    "calls",
		query:  `SELECT call_date, call_count FROM call_volume_daily WHERE caller_phone = $1`,
		weight: weightCall, halfLife: halfLifeCall,
	}

	{
		rows, err := s.db.QueryContext(ctx, callSource.query, phone)
		if err != nil {
			return nil, fmt.Errorf("querying call volume: %w", err)
		}
		defer rows.Close()

		var component float64
		for rows.Next() {
			var date time.Time
			var count int
			if err := rows.Scan(&date, &count); err != nil {
				return nil, fmt.Errorf("scanning call volume: %w", err)
			}
			component += float64(count) * decay(date, callSource.halfLife) * callSource.weight
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("row iteration (calls): %w", err)
		}
		metadata[callSource.key] = component
		totalScore += component
	}

	// Other event signals
	sources := []timeOnlySource{
		{
			key:    "reports",
			query:  `SELECT created_at FROM phone_reports WHERE phone = $1`,
			weight: weightReport, halfLife: halfLifeReport,
		},
		{
			key:    "searches",
			query:  `SELECT searched_at FROM phone_searches WHERE phone = $1`,
			weight: weightSearch, halfLife: halfLifeSearch,
		},
		{
			key:    "feedbacks",
			query:  `SELECT created_at FROM phone_not_spam_feedback WHERE phone = $1`,
			weight: -weightFeedback, halfLife: halfLifeFeedback,
		},
	}

	for _, src := range sources {
		rows, err := s.db.QueryContext(ctx, src.query, phone)
		if err != nil {
			return nil, fmt.Errorf("querying signal (%s): %w", src.key, err)
		}
		defer rows.Close()

		var component float64
		for rows.Next() {
			var t time.Time
			if err := rows.Scan(&t); err != nil {
				return nil, fmt.Errorf("scanning time (%s): %w", src.key, err)
			}
			component += decay(t, src.halfLife) * src.weight
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("row iteration (%s): %w", src.key, err)
		}
		metadata[src.key] = component
		totalScore += component
	}

	totalScore = math.Max(0, math.Min(1, totalScore))

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("marshal metadata: %w", err)
	}

	query := `
		INSERT INTO phone_spam_scores (phone, score, metadata, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (phone) DO UPDATE
		SET score = EXCLUDED.score,
		    metadata = EXCLUDED.metadata,
		    updated_at = EXCLUDED.updated_at
		RETURNING phone, score, updated_at;
	`

	var result PhoneSpamScore
	err = s.db.QueryRowContext(ctx, query, phone, totalScore, metadataJSON, now).Scan(
		&result.Phone, &result.Score, &result.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upserting spam score: %w", err)
	}

	return &result, nil
}
