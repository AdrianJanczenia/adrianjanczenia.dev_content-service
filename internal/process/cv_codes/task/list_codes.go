package task

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type CodeLister interface {
	List(context.Context, int, int, string) ([]data.CVCode, error)
}

type ListCodesTask struct {
	codes CodeLister
}

func NewListCodesTask(codes CodeLister) *ListCodesTask {
	return &ListCodesTask{codes: codes}
}

func (t *ListCodesTask) Execute(ctx context.Context, limit, offset int, status string) ([]data.CVCode, error) {
	return t.codes.List(ctx, limit, offset, status)
}
