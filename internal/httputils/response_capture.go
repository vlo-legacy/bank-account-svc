package httputils

import (
	"bytes"
	"net/http"
)

type BodyCapturingResponse struct {
	http.ResponseWriter
	body       bytes.Buffer
	statusCode int
}

func NewBodyCapturingResponse(w http.ResponseWriter) *BodyCapturingResponse {
	return &BodyCapturingResponse{ResponseWriter: w, statusCode: http.StatusOK}
}

func (b *BodyCapturingResponse) WriteHeader(code int) {
	b.statusCode = code
	b.ResponseWriter.WriteHeader(code)
}

func (b *BodyCapturingResponse) Write(p []byte) (int, error) {
	b.body.Write(p)
	return b.ResponseWriter.Write(p)
}

func (b *BodyCapturingResponse) StatusCode() int {
	return b.statusCode
}

func (b *BodyCapturingResponse) BodyBytes() []byte {
	return b.body.Bytes()
}
