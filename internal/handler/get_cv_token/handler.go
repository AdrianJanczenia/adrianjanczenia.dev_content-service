package get_cv_token

import (
	"context"
	"encoding/json"
	"errors"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
	"github.com/rabbitmq/amqp091-go"
)

type GetCVTokenProcess interface {
	Process(ctx context.Context, code, lang, captchaID string) (string, error)
}

type Handler struct {
	getCVTokenProcess GetCVTokenProcess
}

type requestPayload struct {
	Code      string `json:"code"`
	Lang      string `json:"lang"`
	CaptchaID string `json:"captchaId"`
}

type responsePayload struct {
	Token string `json:"token,omitempty"`
	Error string `json:"error,omitempty"`
}

func NewHandler(cvProcess GetCVTokenProcess) *Handler {
	return &Handler{
		getCVTokenProcess: cvProcess,
	}
}

func (c *Handler) Handle(ctx context.Context, d amqp091.Delivery) (any, error) {
	var req requestPayload
	if err := json.Unmarshal(d.Body, &req); err != nil {
		return responsePayload{Error: appErrors.ErrInvalidInput.Slug}, nil
	}

	token, err := c.getCVTokenProcess.Process(ctx, req.Code, req.Lang, req.CaptchaID)

	response := responsePayload{}
	if err != nil {
		if appErr, ok := errors.AsType[*appErrors.AppError](err); ok {
			response.Error = appErr.Slug
		} else {
			response.Error = appErrors.ErrInternalServerError.Slug
		}
	} else {
		response.Token = token
	}

	return response, nil
}
