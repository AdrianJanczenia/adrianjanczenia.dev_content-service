package task

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
)

type GrantRedeemer interface {
	Redeem(ctx context.Context, tokenDigest []byte, lang string) error
}

type RedeemTokenTask struct {
	redeemer GrantRedeemer
	key      []byte
}

func NewRedeemTokenTask(redeemer GrantRedeemer, encodedKey string) (*RedeemTokenTask, error) {
	key, err := base64.StdEncoding.DecodeString(encodedKey)

	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid CV grant key")
	}

	return &RedeemTokenTask{redeemer: redeemer, key: key}, nil
}

func (t *RedeemTokenTask) Execute(ctx context.Context, token, lang string) error {
	mac := hmac.New(sha256.New, t.key)

	_, _ = mac.Write([]byte("cv-token:v1:"))
	_, _ = mac.Write([]byte(token))

	err := t.redeemer.Redeem(ctx, mac.Sum(nil), lang)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, postgres.ErrGrantLanguage):
		return appErrors.ErrUnsupportedLanguage
	case errors.Is(err, postgres.ErrGrantExpired):
		return appErrors.ErrCVExpired
	default:
		return appErrors.ErrInternalServerError
	}
}
