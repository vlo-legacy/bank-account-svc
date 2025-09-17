package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"runtime/debug"

	"github.com/go-chi/chi/v5"
	"github.com/nyaruka/phonenumbers"
	"github.com/segmentio/kafka-go"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/consts"
)

func (app *application) background(fn func()) {
	app.wg.Add(1)

	go func() {
		defer app.wg.Done()

		defer func() {
			if err := recover(); err != nil {
				app.logger.Errorw("background goroutine panicked",
					"error", err,
					"stacktrace", string(debug.Stack()),
				)
			}
		}()
		fn()
	}()
}

func (app *application) queueSpamScoreRecompute(phone string) {
	app.background(func() {
		payload := map[string]string{"phone": phone}
		b, _ := json.Marshal(payload)
		err := app.kafkaWriter.WriteMessages(context.Background(), kafka.Message{
			Key:   []byte(phone),
			Value: b,
			Topic: consts.RECOMPUTE_SCORE_TOPIC,
		})
		if err != nil {
			app.logger.Error("failed to queue spam score recompute", "err", err)
		}
	})
}

func (app *application) getNormalizedPhoneFromPath(r *http.Request) (string, error) {
	rawPhone := chi.URLParam(r, "phone")
	if rawPhone == "" {
		return "", errors.New("phone number is required")
	}

	decodedPhone, err := url.PathUnescape(rawPhone)
	if err != nil {
		return "", fmt.Errorf("failed to decode phone number: %w", err)
	}

	normalizedPhone, err := normalizePhoneToE164(decodedPhone)
	if err != nil {
		return "", fmt.Errorf("invalid phone number: %w", err)
	}

	return normalizedPhone, nil
}

func (app *application) getNormalizedPhoneFromQuery(r *http.Request) (string, error) {
	rawPhone := r.URL.Query().Get("phone")
	if rawPhone == "" {
		return "", nil
	}

	decodedPhone, err := url.PathUnescape(rawPhone)
	if err != nil {
		return "", fmt.Errorf("failed to decode phone number: %w", err)
	}

	normalizedPhone, err := normalizePhoneToE164(decodedPhone)
	if err != nil {
		return "", fmt.Errorf("invalid phone number: %w", err)
	}

	return normalizedPhone, nil
}

func normalizePhoneToE164(raw string) (string, error) {
	// First try to parse as a regular phone number
	num, err := phonenumbers.Parse(raw, "VN")
	if err == nil && phonenumbers.IsValidNumber(num) {
		return phonenumbers.Format(num, phonenumbers.E164), nil
	}

	// If standard parsing fails, check if it's a local number we want to allow
	// Allow numbers like "1221", "19001081", etc.
	if isAllowedLocalNumber(raw) {
		// For local numbers starting with 0, add +84 prefix
		// For other local numbers like "1221", keep them as-is
		if len(raw) >= 4 && len(raw) <= 10 {
			if raw[0] == '0' {
				return "+84" + raw[1:], nil
			}
			return raw, nil
		}
	}

	return "", fmt.Errorf("invalid phone number")
}

func isAllowedLocalNumber(raw string) bool {
	// Check if the input is a valid local number pattern
	// Allow 4-10 digit numbers that start with common local prefixes
	if len(raw) < 4 || len(raw) > 10 {
		return false
	}

	// Check if it's all digits
	for _, char := range raw {
		if char < '0' || char > '9' {
			return false
		}
	}

	// Allow specific patterns like emergency numbers, service numbers, etc.
	// This can be expanded based on your specific requirements
	return true
}

func classifyScore(score float64) string {
	switch {
	case score < 0.4:
		return "NORMAL"
	case score < 0.6:
		return "WARNING"
	default:
		return "SPAM"
	}
}

// FileUploadResponse represents the response from file-svc
type FileUploadResponse struct {
	Data    []string `json:"data"`
	Code    int      `json:"code"`
	Message string   `json:"message"`
	Success bool     `json:"success"`
}

// uploadMultipleFilesToMinioSingleRequest uploads multiple files in a single request to file-svc
func (app *application) uploadMultipleFilesToMinioSingleRequest(ctx context.Context, files []*multipart.FileHeader, userID, accountNumber string) ([]string, error) {
	// Create a buffer to store the multipart form data
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	// Add accountNumber field
	err := writer.WriteField("accountNumber", accountNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to write accountNumber field: %w", err)
	}

	// Add all files as 'image' fields (matching the curl command format)
	for _, fileHeader := range files {
		file, err := fileHeader.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open file %s: %w", fileHeader.Filename, err)
		}

		// Create form file field with 'image' field name (not 'file')
		part, err := writer.CreateFormFile("image", fileHeader.Filename)
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("failed to create form file for %s: %w", fileHeader.Filename, err)
		}

		// Copy file content to form field
		_, err = io.Copy(part, file)
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to copy file content for %s: %w", fileHeader.Filename, err)
		}
	}

	// Close the writer to finalize the form data
	err = writer.Close()
	if err != nil {
		return nil, fmt.Errorf("failed to close form writer: %w", err)
	}

	// Create HTTP request
	url := fmt.Sprintf("%s/v1/file/evidence-bank-scam", app.config.fileSvcCfg.baseURL)

	req, err := http.NewRequestWithContext(ctx, "POST", url, &buffer)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set content type with boundary
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Identity-Id", userID)

	// Send request
	resp, err := app.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request to file-svc: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("file-svc returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response - assuming it returns an array of FileUploadResponse
	var fileResponses FileUploadResponse
	if err := json.NewDecoder(resp.Body).Decode(&fileResponses); err != nil {
		return nil, fmt.Errorf("failed to decode file-svc response: %w", err)
	}

	filenames := fileResponses.Data

	return filenames, nil
}
