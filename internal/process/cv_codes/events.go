package cv_codes

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type EventLister interface {
	Execute(context.Context, string, int, int) ([]data.CVCodeEvent, error)
}

type EventCounter interface {
	Execute(context.Context, string) (int, error)
}

type EventsProcess struct {
	validateID   IdentityValidator
	validatePage PageValidator
	list         EventLister
	count        EventCounter
}

func NewEventsProcess(validateID IdentityValidator, validatePage PageValidator, list EventLister, count EventCounter) *EventsProcess {
	return &EventsProcess{validateID: validateID, validatePage: validatePage, list: list, count: count}
}

func (p *EventsProcess) Process(ctx context.Context, id string, limit, offset int) (Page[data.CVCodeEvent], error) {
	if err := p.validateID.Execute(id); err != nil {
		return Page[data.CVCodeEvent]{}, err
	}

	if err := p.validatePage.Execute(limit, offset); err != nil {
		return Page[data.CVCodeEvent]{}, err
	}

	items, err := p.list.Execute(ctx, id, limit, offset)
	if err != nil {
		return Page[data.CVCodeEvent]{}, err
	}

	total, err := p.count.Execute(ctx, id)
	if err != nil {
		return Page[data.CVCodeEvent]{}, err
	}

	result := page(items, limit, offset)
	result.Total = &total

	return result, nil
}
