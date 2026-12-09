package cv_codes

import (
	"errors"
	"time"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

var ErrInvalidInput = errors.New("invalid CV code input")

type CreateInput struct {
	Code         string
	Note         string
	MaxDownloads *int
	ExpiresAt    *time.Time
	ActorID      string
}

type Created struct {
	Code   data.CVCode `json:"code"`
	Secret string      `json:"secret"`
}

type Page[T any] struct {
	Items      []T  `json:"items"`
	NextOffset *int `json:"nextOffset"`
	Total      *int `json:"total,omitempty"`
}

func page[T any](items []T, limit, offset int) Page[T] {
	result := Page[T]{Items: items}

	if len(items) > limit {
		result.Items = items[:limit]
		next := offset + limit
		result.NextOffset = &next
	}

	return result
}
