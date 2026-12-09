package task

import "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"

type ValidateStatusTask struct{}

func NewValidateStatusTask() *ValidateStatusTask {
	return &ValidateStatusTask{}
}

func (t *ValidateStatusTask) Execute(status string) (string, error) {
	if status == "" {
		return "all", nil
	}

	switch status {
	case "all", "active", "expired", "used", "inactive":
		return status, nil
	default:
		return "", cv_codes.ErrInvalidInput
	}
}
