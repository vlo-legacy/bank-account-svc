package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrDuplicateNotSpamFeedback = errors.New("positive feedback for this phone number already exists")
)

type PhoneNotSpamFeedback struct {
	ID           uuid.UUID `json:"id"`
	Phone        string    `json:"phone"`
	Reason       string    `json:"reason"`
	Description  string    `json:"description"`
	UserID       uuid.UUID `json:"user_id"`
	CreatedAt    time.Time `json:"created_at"`
	ReporterName *string   `json:"reporter_name,omitempty"`
}

type PhoneNotSpamFeedbackStore struct {
	db *sql.DB
}

func (s *PhoneNotSpamFeedbackStore) Create(ctx context.Context, feedback *PhoneNotSpamFeedback) error {
	query := `
		INSERT INTO phone_not_spam_feedback (
			id,
			phone,
			reason,
			description,
			reporter_user_id
		) VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	feedback.ID = uuid.New()

	err := s.db.QueryRowContext(
		ctx,
		query,
		feedback.ID,
		feedback.Phone,
		feedback.Reason,
		feedback.Description,
		feedback.UserID,
	).Scan(&feedback.CreatedAt)

	if err != nil {
		switch {
		case strings.Contains(err.Error(), `duplicate key value violates unique constraint "phone_not_spam_feedback_unique"`):
			return ErrDuplicateNotSpamFeedback
		default:
			return err
		}
	}

	return nil
}

func (s *PhoneNotSpamFeedbackStore) GetByPhoneAndUser(ctx context.Context, phone string, userID uuid.UUID) (*PhoneNotSpamFeedback, error) {
	const query = `
        SELECT
            id,
            phone,
            reason,
            description,
            reporter_user_id,
            created_at
        FROM phone_not_spam_feedback
        WHERE phone = $1 AND reporter_user_id = $2
        LIMIT 1
    `

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var f PhoneNotSpamFeedback
	err := s.db.QueryRowContext(ctx, query, phone, userID).Scan(
		&f.ID,
		&f.Phone,
		&f.Reason,
		&f.Description,
		&f.UserID,
		&f.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("query phone_not_spam_feedback by phone and user: %w", err)
	}

	return &f, nil
}

func (s *PhoneNotSpamFeedbackStore) GetByPhoneNumber(ctx context.Context, phone string, pg PaginatedQuery) ([]PhoneNotSpamFeedback, Metadata, error) {
	const query = `
        SELECT
            count(*) OVER(),
            f.id,
            f.phone,
            f.reason,
            f.description,
            f.reporter_user_id,
            f.created_at,
            u.full_name
        FROM phone_not_spam_feedback f
        LEFT JOIN users u ON u.id = f.reporter_user_id
        WHERE f.phone = $1
        ORDER BY f.created_at DESC
        LIMIT $2 OFFSET $3
    `

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, phone, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("query phone_not_spam_feedback with user: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	feedbacks := []PhoneNotSpamFeedback{}

	for rows.Next() {
		var f PhoneNotSpamFeedback
		if err := rows.Scan(
			&totalRecords,
			&f.ID,
			&f.Phone,
			&f.Reason,
			&f.Description,
			&f.UserID,
			&f.CreatedAt,
			&f.ReporterName,
		); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan phone_not_spam_feedback with user: %w", err)
		}
		feedbacks = append(feedbacks, f)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return feedbacks, metadata, nil
}
