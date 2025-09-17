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
	ErrDuplicateReport = errors.New("a report for this phone number already exists")
)

type PhoneReport struct {
	ID               uuid.UUID  `json:"id"`
	Phone            string     `json:"phone"`
	AnnoyanceLevelID *uuid.UUID `json:"-"`
	SuggestName      string     `json:"suggest_name"`
	ReportType       string     `json:"report_type"`
	Description      string     `json:"description"`
	ReporterUserID   uuid.UUID  `json:"reporter_user_id"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"-"`

	AnnoyanceCode     *string `json:"annoyance_code,omitempty"`
	AnnoyanceSeverity *int    `json:"annoyance_severity,omitempty"`

	ReporterName *string `json:"reporter_name,omitempty"`
}

type PhoneReportList struct {
	Phone       string  `json:"phone"`
	ReportCount int     `json:"report_count"`
	FullName    *string `json:"full_name"`
	UserID      *string `json:"user_id"`
	Score       float64 `json:"score"`
	SpamLabel   *string `json:"spam_label"`
}

type PhoneReportStore struct {
	db *sql.DB
}

func (s *PhoneReportStore) Create(ctx context.Context, report *PhoneReport) error {
	query := `
		INSERT INTO phone_reports (
			id,
			phone,
			annoyance_level_id,
			suggest_name,
			report_type,
			description,
			reporter_user_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING created_at, updated_at
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	report.ID = uuid.New()

	err := s.db.QueryRowContext(
		ctx,
		query,
		report.ID,
		report.Phone,
		report.AnnoyanceLevelID,
		report.SuggestName,
		report.ReportType,
		report.Description,
		report.ReporterUserID,
	).Scan(
		&report.CreatedAt,
		&report.UpdatedAt,
	)

	if err != nil {
		switch {
		case strings.Contains(err.Error(), `duplicate key value violates unique constraint "phone_reports_unique"`):
			return ErrDuplicateReport
		default:
			return err
		}
	}

	return err
}

func (s *PhoneReportStore) GetByPhoneAndUser(ctx context.Context, phone string, userID uuid.UUID) (*PhoneReport, error) {
	const query = `
        SELECT
            pr.id,
            pr.phone,
            pr.annoyance_level_id,
            al.code,
            al.severity,
            pr.suggest_name,
            pr.report_type,
            pr.description,
            pr.reporter_user_id,
            pr.created_at,
            pr.updated_at
        FROM phone_reports pr
        LEFT JOIN annoyance_levels al ON pr.annoyance_level_id = al.id
        WHERE pr.phone = $1 AND pr.reporter_user_id = $2
        LIMIT 1
    `

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var r PhoneReport
	err := s.db.QueryRowContext(ctx, query, phone, userID).Scan(
		&r.ID,
		&r.Phone,
		&r.AnnoyanceLevelID,
		&r.AnnoyanceCode,
		&r.AnnoyanceSeverity,
		&r.SuggestName,
		&r.ReportType,
		&r.Description,
		&r.ReporterUserID,
		&r.CreatedAt,
		&r.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("query phone report by phone and user: %w", err)
	}

	return &r, nil
}

func (s *PhoneReportStore) GetByPhoneNumber(ctx context.Context, phone string, pg PaginatedQuery) ([]PhoneReport, Metadata, error) {
	const query = `
        SELECT
			count(*) OVER(),
            pr.id,
            pr.phone,
            pr.annoyance_level_id,
            al.code,
            al.severity,
            pr.suggest_name,
            pr.report_type,
            pr.description,
            pr.reporter_user_id,
            pr.created_at,
            pr.updated_at,
			u.full_name
        FROM phone_reports pr
        LEFT JOIN annoyance_levels al ON pr.annoyance_level_id = al.id
		LEFT JOIN users u ON u.id = pr.reporter_user_id
        WHERE pr.phone = $1
        ORDER BY pr.created_at DESC
        LIMIT $2 OFFSET $3
    `

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, phone, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("query phone reports: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	reports := []PhoneReport{}

	for rows.Next() {
		var r PhoneReport
		if err := rows.Scan(
			&totalRecords,
			&r.ID,
			&r.Phone,
			&r.AnnoyanceLevelID,
			&r.AnnoyanceCode,
			&r.AnnoyanceSeverity,
			&r.SuggestName,
			&r.ReportType,
			&r.Description,
			&r.ReporterUserID,
			&r.CreatedAt,
			&r.UpdatedAt,
			&r.ReporterName,
		); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan phone report: %w", err)
		}
		reports = append(reports, r)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return reports, metadata, nil
}

func (s *PhoneReportStore) DeleteByPhoneAndUser(ctx context.Context, phone string, userID uuid.UUID) error {
	query := `
		DELETE FROM phone_reports
		WHERE phone = $1 AND reporter_user_id = $2
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, phone, userID)
	if err != nil {
		return fmt.Errorf("failed to delete phone report by phone and user: %w", err)
	}

	return nil
}

type SuggestNameStat struct {
	SuggestName string `json:"suggest_name"`
	Count       int    `json:"count"`
}

func (s *PhoneReportStore) GetSuggestNameStatistics(ctx context.Context, phone string, pg PaginatedQuery) ([]SuggestNameStat, Metadata, error) {
	// const query = `
	// 	SELECT count(*) OVER(), suggest_name, COUNT(*)
	// 	FROM phone_reports
	// 	WHERE phone = $1
	// 	GROUP BY suggest_name
	// 	ORDER BY COUNT(*) DESC
	// 	LIMIT $2 OFFSET $3
	// `

	const query = `SELECT COUNT(*) OVER() AS total_groups,
       	suggest_name,
       	COUNT(*) AS cnt
		FROM phone_reports
		WHERE phone = $1
		GROUP BY suggest_name
		ORDER BY cnt DESC
		LIMIT $2 OFFSET $3
		`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, phone, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("query suggest name stats: %w", err)
	}
	defer rows.Close()

	totalRecords := 0
	stats := []SuggestNameStat{}

	for rows.Next() {
		var stat SuggestNameStat
		if err := rows.Scan(&totalRecords, &stat.SuggestName, &stat.Count); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan suggest name stat: %w", err)
		}
		stats = append(stats, stat)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)
	return stats, metadata, nil
}

func (s *PhoneReportStore) GetCountByPhoneNumber(ctx context.Context, phone string) (int, error) {
	const query = `
        SELECT COUNT(*)
        FROM phone_reports
        WHERE phone = $1
    `

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var count int
	err := s.db.QueryRowContext(ctx, query, phone).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count phone reports: %w", err)
	}

	return count, nil
}

type ReportTypeStat struct {
	ReportType string `json:"report_type"`
	Count      int    `json:"count"`
}

type ReportStatistics struct {
	Total  int              `json:"total"`
	ByType []ReportTypeStat `json:"by_type"`
}

func (s *PhoneReportStore) GetReportStatistics(ctx context.Context) (ReportStatistics, error) {
	const query = `
		WITH per_type AS (
			SELECT report_type, COUNT(*) AS count
			FROM phone_reports
			GROUP BY report_type
		),
		total AS (
			SELECT COUNT(*) AS total FROM phone_reports
		)
		SELECT report_type, count FROM per_type
		UNION ALL
		SELECT 'all' AS report_type, total AS count FROM total
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return ReportStatistics{}, fmt.Errorf("query report statistics: %w", err)
	}
	defer rows.Close()

	var stats ReportStatistics
	stats.ByType = []ReportTypeStat{}

	for rows.Next() {
		var stat ReportTypeStat
		if err := rows.Scan(&stat.ReportType, &stat.Count); err != nil {
			return ReportStatistics{}, fmt.Errorf("scan report stat: %w", err)
		}

		if stat.ReportType == "all" {
			stats.Total = stat.Count
		} else {
			stats.ByType = append(stats.ByType, stat)
		}
	}

	if err := rows.Err(); err != nil {
		return ReportStatistics{}, fmt.Errorf("rows error: %w", err)
	}

	return stats, nil
}

func (s *PhoneReportStore) GetListReport(ctx context.Context, phone string, pg PaginatedQuery) ([]PhoneReportList, Metadata, error) {
	const query = `
		SELECT
			COUNT(*) OVER(),
			pr.phone,
			count(pr.id) as report_count,
			u.full_name,
			u.id,
			COALESCE(ps.score, 0) as score,
			lsm.label as spam_label
		FROM phone_reports pr
		LEFT JOIN phone_spam_scores ps ON pr.phone = ps.phone
		LEFT JOIN latest_phone_spam_label lsm ON lsm.phone = pr.phone
		LEFT JOIN users u ON u.phone = pr.phone
		WHERE ($1 = '' OR pr.phone = $1)
		GROUP BY pr.phone, ps.score, u.full_name, u.id, lsm.label
		ORDER BY report_count DESC
		LIMIT $2 OFFSET $3
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, phone, pg.limit(), pg.offset())
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("query phone reports: %w", err)
	}
	defer rows.Close()

	var totalRecords int
	reports := []PhoneReportList{}

	for rows.Next() {
		var report PhoneReportList
		if err := rows.Scan(&totalRecords, &report.Phone, &report.ReportCount, &report.FullName, &report.UserID, &report.Score, &report.SpamLabel); err != nil {
			return nil, Metadata{}, fmt.Errorf("scan phone report: %w", err)
		}
		reports = append(reports, report)
	}

	if err := rows.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("rows error: %w", err)
	}

	metadata := calculateMetadata(totalRecords, pg.Page, pg.PageSize)

	return reports, metadata, nil
}
