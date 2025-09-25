package main

import (
	"encoding/json"
	"math"
	"net/http"

	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"

	"github.com/go-playground/validator/v10"
)

var Validate *validator.Validate

func init() {
	Validate = validator.New(validator.WithRequiredStructEnabled())
}

func writeJSON(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(data)
}

func readJSON(w http.ResponseWriter, r *http.Request, data any) error {
	maxBytes := 1_048_578 // 1mb
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxBytes))

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	return decoder.Decode(data)
}

func writeJSONError(w http.ResponseWriter, status int, message string) error {
	type envelope struct {
		Error string `json:"error"`
	}

	return writeJSON(w, status, &envelope{Error: message})
}

func (app *application) jsonResponse(w http.ResponseWriter, status int, data any) error {
	type contentEnvelope struct {
		Content any `json:"content"`
	}

	type responseEnvelope struct {
		Data    contentEnvelope `json:"data"`
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Success bool            `json:"success"`
	}

	env := responseEnvelope{
		Data: contentEnvelope{
			Content: data,
		},
		Code:    status,
		Message: "Success",
		Success: true,
	}

	return writeJSON(w, status, env)
}

func (app *application) jsonResponseWithMetadata(w http.ResponseWriter, status int, data any, metadata store.Metadata) error {
	type contentEnvelope struct {
		Content    any `json:"content"`
		Total      int `json:"total"`
		Page       int `json:"page"`
		Size       int `json:"size"`
		TotalPages int `json:"totalPages"`
	}

	type responseEnvelope struct {
		Data    contentEnvelope `json:"data"`
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Success bool            `json:"success"`
	}

	if data == nil {
		data = []any{}
	}

	env := responseEnvelope{
		Data: contentEnvelope{
			Content:    data,
			Total:      metadata.TotalRecords,
			Page:       int(math.Max(0, float64(metadata.CurrentPage-1))), // temporary fix to start at page 0
			Size:       metadata.PageSize,
			TotalPages: metadata.LastPage,
		},
		Code:    status,
		Message: "Success",
		Success: true,
	}

	return writeJSON(w, status, env)
}

func parseJSONBody(data []byte) any {
	if json.Valid(data) {
		var body any
		_ = json.Unmarshal(data, &body)
		return body
	}
	return nil
}
