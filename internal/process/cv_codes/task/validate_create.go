package task

import (
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
	"github.com/google/uuid"
)

var customCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{4,64}$`)

type ValidateCreateTask struct {
	now func() time.Time
}

func NewValidateCreateTask(now func() time.Time) *ValidateCreateTask {
	return &ValidateCreateTask{now: now}
}

func (t *ValidateCreateTask) Execute(input cv_codes.CreateInput) error {
	if _, err := uuid.Parse(input.ActorID); err != nil {
		return cv_codes.ErrInvalidInput
	}

	if input.Code != "" && !customCodePattern.MatchString(input.Code) {
		return cv_codes.ErrInvalidInput
	}

	if !utf8.ValidString(input.Note) || utf8.RuneCountInString(input.Note) > 1000 {
		return cv_codes.ErrInvalidInput
	}

	if input.MaxDownloads != nil && (*input.MaxDownloads < 1 || *input.MaxDownloads > 1_000_000) {
		return cv_codes.ErrInvalidInput
	}

	if input.ExpiresAt != nil && !input.ExpiresAt.After(t.now()) {
		return cv_codes.ErrInvalidInput
	}

	return nil
}
