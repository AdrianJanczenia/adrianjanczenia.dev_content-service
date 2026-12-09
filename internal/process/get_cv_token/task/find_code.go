package task

import (
	"context"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
)

type CodeFinder interface {
	FindID(ctx context.Context, digest []byte) (string, error)
}

type CodeHasher interface {
	Execute(code string) (string, []byte, error)
}

type FindCodeTask struct {
	finder CodeFinder
	hasher CodeHasher
}

func NewFindCodeTask(finder CodeFinder, hasher CodeHasher) *FindCodeTask {
	return &FindCodeTask{finder: finder, hasher: hasher}
}

func (t *FindCodeTask) Execute(ctx context.Context, code string) (string, error) {
	_, digest, err := t.hasher.Execute(code)
	if err != nil {
		return "", appErrors.ErrInternalServerError
	}

	id, err := t.finder.FindID(ctx, digest)
	if err != nil {
		return "", appErrors.ErrInternalServerError
	}

	return id, nil
}
