package task

import "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"

type ValidateRequestTask struct {
	cvFilePaths map[string]string
}

func NewValidateRequestTask(cvFilePaths map[string]string) *ValidateRequestTask {
	return &ValidateRequestTask{cvFilePaths: cvFilePaths}
}

func (t *ValidateRequestTask) Execute(code, lang, captchaID string) error {
	if _, ok := t.cvFilePaths[lang]; !ok {
		return errors.ErrUnsupportedLanguage
	}

	if captchaID == "" || len(captchaID) > 128 {
		return errors.ErrCaptchaNotFound
	}
	if code == "" || len(code) > 256 {
		return errors.ErrInvalidInput
	}

	return nil
}
