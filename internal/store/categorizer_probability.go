package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type CategorizerProbability struct {
	ID        uuid.UUID  `json:"id"`
	Word      string     `json:"word"`
	ProbHam   *float64   `json:"prob_ham"`
	ProbSpam  *float64   `json:"prob_spam"`
	TfHam     *float64   `json:"tf_ham"`
	TfSpam    *float64   `json:"tf_spam"`
	IdfHam    *float64   `json:"idf_ham"`
	IdfSpam   *float64   `json:"idf_spam"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	CreatedBy *uuid.UUID `json:"created_by"`
	UpdatedBy *uuid.UUID `json:"updated_by"`
}

type CategorizerProbabilityStore struct {
	db *sql.DB
}

func (s *CategorizerProbabilityStore) GetByWord(ctx context.Context, word string) (*CategorizerProbability, error) {
	query := `
		SELECT id, word, prob_ham, prob_spam, tf_ham, tf_spam, idf_ham, idf_spam, 
		       status, created_at, updated_at, created_by, updated_by
		FROM categorizer_probability
		WHERE word = $1 AND status = 'active'
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	cp := &CategorizerProbability{}
	err := s.db.QueryRowContext(ctx, query, word).Scan(
		&cp.ID,
		&cp.Word,
		&cp.ProbHam,
		&cp.ProbSpam,
		&cp.TfHam,
		&cp.TfSpam,
		&cp.IdfHam,
		&cp.IdfSpam,
		&cp.Status,
		&cp.CreatedAt,
		&cp.UpdatedAt,
		&cp.CreatedBy,
		&cp.UpdatedBy,
	)
	if err != nil {
		switch err {
		case sql.ErrNoRows:
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	return cp, nil
}

func (s *CategorizerProbabilityStore) Create(ctx context.Context, cp *CategorizerProbability) error {
	query := `
		INSERT INTO categorizer_probability (word, prob_ham, prob_spam, tf_ham, tf_spam, idf_ham, idf_spam, status, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(
		ctx,
		query,
		cp.Word,
		cp.ProbHam,
		cp.ProbSpam,
		cp.TfHam,
		cp.TfSpam,
		cp.IdfHam,
		cp.IdfSpam,
		cp.Status,
		cp.CreatedAt,
		cp.UpdatedAt,
		cp.CreatedBy,
		cp.UpdatedBy,
	).Scan(&cp.ID)

	return err
}

func (s *CategorizerProbabilityStore) Update(ctx context.Context, cp *CategorizerProbability) error {
	query := `
		UPDATE categorizer_probability 
		SET prob_ham = $3, prob_spam = $4, tf_ham = $5, tf_spam = $6, idf_ham = $7, idf_spam = $8, 
		    status = $9, updated_at = $10, updated_by = $11
		WHERE id = $1 AND word = $2
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(
		ctx,
		query,
		cp.ID,
		cp.Word,
		cp.ProbHam,
		cp.ProbSpam,
		cp.TfHam,
		cp.TfSpam,
		cp.IdfHam,
		cp.IdfSpam,
		cp.Status,
		cp.UpdatedAt,
		cp.UpdatedBy,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *CategorizerProbabilityStore) GetList(ctx context.Context, pg PaginatedQuery) ([]CategorizerProbability, Metadata, error) {
	query := `
		SELECT count(*) OVER(), id, word, prob_ham, prob_spam, tf_ham, tf_spam, idf_ham, idf_spam,
		       status, created_at, updated_at, created_by, updated_by
		FROM categorizer_probability
		WHERE status = 'active'
		ORDER BY word ASC
		LIMIT $1 OFFSET $2
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, err
	}
	defer rows.Close()

	var totalRecords int
	var items []CategorizerProbability

	for rows.Next() {
		var cp CategorizerProbability
		err := rows.Scan(
			&totalRecords,
			&cp.ID,
			&cp.Word,
			&cp.ProbHam,
			&cp.ProbSpam,
			&cp.TfHam,
			&cp.TfSpam,
			&cp.IdfHam,
			&cp.IdfSpam,
			&cp.Status,
			&cp.CreatedAt,
			&cp.UpdatedAt,
			&cp.CreatedBy,
			&cp.UpdatedBy,
		)
		if err != nil {
			return nil, Metadata{}, err
		}
		items = append(items, cp)
	}

	if err = rows.Err(); err != nil {
		return nil, Metadata{}, err
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return items, metadata, nil
}

func (s *CategorizerProbabilityStore) Delete(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE categorizer_probability 
		SET status = 'deleted', updated_at = NOW()
		WHERE id = $1 AND status = 'active'
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *CategorizerProbabilityStore) GetByID(ctx context.Context, id uuid.UUID) (*CategorizerProbability, error) {
	query := `
		SELECT id, word, prob_ham, prob_spam, tf_ham, tf_spam, idf_ham, idf_spam, 
		       status, created_at, updated_at, created_by, updated_by
		FROM categorizer_probability
		WHERE id = $1 AND status = 'active'
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	cp := &CategorizerProbability{}
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&cp.ID,
		&cp.Word,
		&cp.ProbHam,
		&cp.ProbSpam,
		&cp.TfHam,
		&cp.TfSpam,
		&cp.IdfHam,
		&cp.IdfSpam,
		&cp.Status,
		&cp.CreatedAt,
		&cp.UpdatedAt,
		&cp.CreatedBy,
		&cp.UpdatedBy,
	)
	if err != nil {
		switch err {
		case sql.ErrNoRows:
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	return cp, nil
}
