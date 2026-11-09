package task

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type EventLister interface {
	Events(context.Context, string, int, int) ([]data.CVCodeEvent, error)
}

type ListEventsTask struct {
	codes EventLister
}

func NewListEventsTask(codes EventLister) *ListEventsTask {
	return &ListEventsTask{codes: codes}
}

func (t *ListEventsTask) Execute(ctx context.Context, id string, limit, offset int) ([]data.CVCodeEvent, error) {
	return t.codes.Events(ctx, id, limit, offset)
}
