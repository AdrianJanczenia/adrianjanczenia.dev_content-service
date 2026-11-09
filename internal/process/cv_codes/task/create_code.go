package task

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
)

type CodeCreator interface {
	Create(context.Context, postgres.NewCVCode) (data.CVCode, error)
}

type CreateCodeTask struct {
	codes CodeCreator
}

func NewCreateCodeTask(codes CodeCreator) *CreateCodeTask {
	return &CreateCodeTask{codes: codes}
}

func (t *CreateCodeTask) Execute(ctx context.Context, input postgres.NewCVCode) (data.CVCode, error) {
	return t.codes.Create(ctx, input)
}
