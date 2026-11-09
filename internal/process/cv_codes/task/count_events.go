package task

import "context"

type EventCounter interface {
	CountEvents(context.Context, string) (int, error)
}

type CountEventsTask struct {
	codes EventCounter
}

func NewCountEventsTask(codes EventCounter) *CountEventsTask {
	return &CountEventsTask{codes: codes}
}

func (t *CountEventsTask) Execute(ctx context.Context, id string) (int, error) {
	return t.codes.CountEvents(ctx, id)
}
