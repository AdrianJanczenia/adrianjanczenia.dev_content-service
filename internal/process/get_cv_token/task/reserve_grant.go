package task

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
)

type GrantReserver interface {
	Reserve(ctx context.Context, codeID, captchaID, lang string, tokenDigest []byte, ttl time.Duration) error
}

type ReserveGrantTask struct {
	reserver GrantReserver
	key      []byte
	ttl      time.Duration
}

func NewReserveGrantTask(reserver GrantReserver, encodedKey string, ttl time.Duration) (*ReserveGrantTask, error) {
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != 32 || ttl <= 0 {
		return nil, errors.New("invalid CV grant configuration")
	}

	return &ReserveGrantTask{reserver: reserver, key: key, ttl: ttl}, nil
}

func (t *ReserveGrantTask) Execute(ctx context.Context, codeID, captchaID, lang, token string) error {
	mac := hmac.New(sha256.New, t.key)

	_, _ = mac.Write([]byte("cv-token:v1:"))
	_, _ = mac.Write([]byte(token))

	err := t.reserver.Reserve(ctx, codeID, captchaID, lang, mac.Sum(nil), t.ttl)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, postgres.ErrCodeExpired):
		return appErrors.ErrCVCodeExpired
	case errors.Is(err, postgres.ErrCodeInactive):
		return appErrors.ErrCVCodeInactive
	case errors.Is(err, postgres.ErrCodeLimit):
		return appErrors.ErrCVCodeLimit
	case errors.Is(err, postgres.ErrGrantConflict), errors.Is(err, postgres.ErrGrantExpired):
		return appErrors.ErrCVExpired
	default:
		return appErrors.ErrInternalServerError
	}
}
