package task

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

type PrepareCodeTask struct {
	key []byte
}

func NewPrepareCodeTask(encodedKey string) (*PrepareCodeTask, error) {
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid CV code key")
	}

	return &PrepareCodeTask{key: key}, nil
}

func (t *PrepareCodeTask) Execute(code string) (string, []byte, error) {
	if code == "" {
		var random [24]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", nil, err
		}
		code = "CV-" + base64.RawURLEncoding.EncodeToString(random[:])
	}

	mac := hmac.New(sha256.New, t.key)
	_, _ = mac.Write([]byte("cv-code:v1:"))
	_, _ = mac.Write([]byte(code))

	return code, mac.Sum(nil), nil
}
