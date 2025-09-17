package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type CallVolumeStore struct {
	db *sql.DB
}

func (s *CallVolumeStore) AddCall(ctx context.Context, callerPhone string, callTime time.Time) error {
	query := `
		INSERT INTO call_volume_daily (caller_phone, call_date, call_count)
		VALUES ($1, $2, 1)
		ON CONFLICT (caller_phone, call_date)
		DO UPDATE SET call_count = call_volume_daily.call_count + 1
	`

	callDate := callTime.UTC().Truncate(24 * time.Hour)

	_, err := s.db.ExecContext(ctx, query, callerPhone, callDate)
	if err != nil {
		return fmt.Errorf("failed to add call volume: %w", err)
	}

	return nil
}

func (s *CallVolumeStore) GetPhoneNumbersInDateRange(ctx context.Context, fromDate, toDate time.Time) ([]string, error) {
	query := `
		SELECT DISTINCT caller_phone 
		FROM call_volume_daily 
		WHERE call_date >= $1 AND call_date <= $2
		ORDER BY caller_phone
	`

	fromDateTrunc := fromDate.UTC().Truncate(24 * time.Hour)
	toDateTrunc := toDate.UTC().Truncate(24 * time.Hour)

	rows, err := s.db.QueryContext(ctx, query, fromDateTrunc, toDateTrunc)
	if err != nil {
		return nil, fmt.Errorf("failed to get phone numbers in date range: %w", err)
	}
	defer rows.Close()

	var phoneNumbers []string
	for rows.Next() {
		var phone string
		if err := rows.Scan(&phone); err != nil {
			return nil, fmt.Errorf("failed to scan phone number: %w", err)
		}
		phoneNumbers = append(phoneNumbers, phone)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row iteration error: %w", err)
	}

	return phoneNumbers, nil
}
