package store

import (
	"fmt"

	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/env"
)

func GetFileURL(filePath string) string {
	if filePath == "" {
		return ""
	}

	fileServerURL := env.GetString("FILE_SERVER_URL", "https://api6-vlo.osdev.cloud/v1/file")
	return fmt.Sprintf("%s/%s", fileServerURL, filePath)
}
