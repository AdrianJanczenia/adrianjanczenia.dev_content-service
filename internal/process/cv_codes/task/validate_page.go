package task

import "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"

type ValidatePageTask struct{}

func NewValidatePageTask() *ValidatePageTask {
	return &ValidatePageTask{}
}

func (t *ValidatePageTask) Execute(limit, offset int) error {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100_000 {
		return cv_codes.ErrInvalidInput
	}

	return nil
}
