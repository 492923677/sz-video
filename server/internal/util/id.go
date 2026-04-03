package util

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func NewID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}

	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(buffer))
}

func SlugifyFileName(filename string) string {
	dotIndex := strings.LastIndex(filename, ".")
	extension := ""
	base := filename

	if dotIndex >= 0 {
		extension = strings.ToLower(filename[dotIndex:])
		base = filename[:dotIndex]
	}

	base = strings.ToLower(strings.TrimSpace(base))
	var builder strings.Builder
	lastDash := false

	for _, char := range base {
		isAlphaNumeric := (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9')
		if isAlphaNumeric {
			builder.WriteRune(char)
			lastDash = false
			continue
		}

		if !lastDash {
			builder.WriteRune('-')
			lastDash = true
		}
	}

	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "asset"
	}

	return slug + extension
}
