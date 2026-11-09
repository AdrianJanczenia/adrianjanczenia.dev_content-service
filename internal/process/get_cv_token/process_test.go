package get_cv_token

import (
	"context"
	"errors"
	"testing"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
)

type fakeValidateRequest struct {
	err   error
	calls int
}

func (f *fakeValidateRequest) Execute(code, lang, captchaID string) error {
	f.calls++
	if code == "" || lang != "pl" || captchaID != "captcha-id" {
		return appErrors.ErrInvalidInput
	}
	return f.err
}

type fakeFindCode struct {
	calls int
}

func (f *fakeFindCode) Execute(_ context.Context, code string) (string, error) {
	f.calls++
	if code == "correct" {
		return "code-id", nil
	}
	return "", nil
}

type fakeReserveGrant struct {
	calls  int
	codeID string
}

func (f *fakeReserveGrant) Execute(_ context.Context, codeID, captchaID, lang, token string) error {
	f.calls++
	f.codeID = codeID
	if captchaID != "captcha-id" || lang != "pl" || token != "token" {
		return appErrors.ErrInvalidInput
	}
	return nil
}

type fakeIssueToken struct {
	err         error
	calls       int
	codeCorrect bool
}

func (f *fakeIssueToken) Execute(_ context.Context, captchaID, lang string, codeCorrect bool) (string, error) {
	f.calls++
	f.codeCorrect = codeCorrect
	if captchaID != "captcha-id" || lang != "pl" {
		return "", appErrors.ErrInvalidInput
	}
	return "token", f.err
}

func TestProcessValidatesBeforeIssuing(t *testing.T) {
	validator := &fakeValidateRequest{err: appErrors.ErrUnsupportedLanguage}
	finder := &fakeFindCode{}
	issuer := &fakeIssueToken{}
	reserver := &fakeReserveGrant{}
	_, err := NewProcess(validator, finder, issuer, reserver).Process(context.Background(), "correct", "pl", "captcha-id")
	if !errors.Is(err, appErrors.ErrUnsupportedLanguage) || validator.calls != 1 || finder.calls != 0 || issuer.calls != 0 || reserver.calls != 0 {
		t.Fatalf("validation should stop before code lookup and token issue: err=%v, calls=%d/%d/%d/%d", err, validator.calls, finder.calls, issuer.calls, reserver.calls)
	}
}

func TestProcessPassesCodeResultToIssuerAndReservation(t *testing.T) {
	for _, tc := range []struct {
		code    string
		correct bool
	}{
		{code: "correct", correct: true},
		{code: "wrong", correct: false},
	} {
		validator := &fakeValidateRequest{}
		finder := &fakeFindCode{}
		issuer := &fakeIssueToken{}
		reserver := &fakeReserveGrant{}
		token, err := NewProcess(validator, finder, issuer, reserver).Process(context.Background(), tc.code, "pl", "captcha-id")
		if err != nil || token != "token" || issuer.codeCorrect != tc.correct || validator.calls != 1 || finder.calls != 1 || issuer.calls != 1 || reserver.calls != 1 {
			t.Fatalf("code %q: token=%q err=%v correct=%t calls=%d/%d/%d/%d", tc.code, token, err, issuer.codeCorrect, validator.calls, finder.calls, issuer.calls, reserver.calls)
		}
	}
}
