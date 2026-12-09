package cv_codes

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type PageValidator interface{ Execute(limit, offset int) error }

type StatusValidator interface{ Execute(string) (string, error) }

type CodeLister interface {
	Execute(context.Context, int, int, string) ([]data.CVCode, error)
}

type ListProcess struct {
	validate       PageValidator
	validateStatus StatusValidator
	list           CodeLister
}

func NewListProcess(validate PageValidator, validateStatus StatusValidator, list CodeLister) *ListProcess {
	return &ListProcess{validate: validate, validateStatus: validateStatus, list: list}
}

func (p *ListProcess) Process(ctx context.Context, limit, offset int, rawStatus string) (Page[data.CVCode], error) {
	if err := p.validate.Execute(limit, offset); err != nil {
		return Page[data.CVCode]{}, err
	}

	status, err := p.validateStatus.Execute(rawStatus)
	if err != nil {
		return Page[data.CVCode]{}, err
	}

	items, err := p.list.Execute(ctx, limit, offset, status)
	if err != nil {
		return Page[data.CVCode]{}, err
	}

	return page(items, limit, offset), nil
}
