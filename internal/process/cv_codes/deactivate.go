package cv_codes

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type IdentityValidator interface{ Execute(id string) error }

type CodeDeactivator interface {
	Execute(context.Context, string, string) (data.CVCode, error)
}

type DeactivateProcess struct {
	validate   IdentityValidator
	deactivate CodeDeactivator
}

func NewDeactivateProcess(validate IdentityValidator, deactivate CodeDeactivator) *DeactivateProcess {
	return &DeactivateProcess{validate: validate, deactivate: deactivate}
}

func (p *DeactivateProcess) Process(ctx context.Context, id, actorID string) (data.CVCode, error) {
	if err := p.validate.Execute(id); err != nil {
		return data.CVCode{}, err
	}

	if err := p.validate.Execute(actorID); err != nil {
		return data.CVCode{}, err
	}

	return p.deactivate.Execute(ctx, id, actorID)
}
