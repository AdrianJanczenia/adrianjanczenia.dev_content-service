package cv_codes

import (
	"context"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
	"github.com/google/uuid"
)

type CreateValidator interface{ Execute(CreateInput) error }

type CodePreparer interface {
	Execute(string) (string, []byte, error)
}

type CodeCreator interface {
	Execute(context.Context, postgres.NewCVCode) (data.CVCode, error)
}

type CreateProcess struct {
	validate CreateValidator
	prepare  CodePreparer
	create   CodeCreator
}

func NewCreateProcess(validate CreateValidator, prepare CodePreparer, create CodeCreator) *CreateProcess {
	return &CreateProcess{validate: validate, prepare: prepare, create: create}
}

func (p *CreateProcess) Process(ctx context.Context, input CreateInput) (Created, error) {
	if err := p.validate.Execute(input); err != nil {
		return Created{}, err
	}

	secret, digest, err := p.prepare.Execute(input.Code)
	if err != nil {
		return Created{}, err
	}

	code, err := p.create.Execute(ctx, postgres.NewCVCode{
		ID: uuid.NewString(), Digest: digest, Note: input.Note,
		MaxDownloads: input.MaxDownloads, ExpiresAt: input.ExpiresAt, ActorID: input.ActorID,
	})
	if err != nil {
		return Created{}, err
	}

	return Created{Code: code, Secret: secret}, nil
}
