package task

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type CodeDeactivator interface {
	Deactivate(context.Context, string, string) (data.CVCode, error)
}

type DeactivateCodeTask struct {
	codes CodeDeactivator
}

func NewDeactivateCodeTask(codes CodeDeactivator) *DeactivateCodeTask {
	return &DeactivateCodeTask{codes: codes}
}

func (t *DeactivateCodeTask) Execute(ctx context.Context, id, actorID string) (data.CVCode, error) {
	return t.codes.Deactivate(ctx, id, actorID)
}
