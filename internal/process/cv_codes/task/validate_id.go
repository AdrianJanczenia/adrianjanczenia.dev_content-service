package task

import (
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
	"github.com/google/uuid"
)

type ValidateIDTask struct{}

func NewValidateIDTask() *ValidateIDTask {
	return &ValidateIDTask{}
}

func (t *ValidateIDTask) Execute(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return cv_codes.ErrInvalidInput
	}

	return nil
}
