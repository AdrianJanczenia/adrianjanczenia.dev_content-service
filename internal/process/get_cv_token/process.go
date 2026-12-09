package get_cv_token

import "context"

type ValidateRequestTask interface {
	Execute(code, lang, captchaID string) error
}

type FindCodeTask interface {
	Execute(ctx context.Context, code string) (string, error)
}

type IssueTokenTask interface {
	Execute(ctx context.Context, captchaID, lang string, codeCorrect bool) (string, error)
}

type ReserveGrantTask interface {
	Execute(ctx context.Context, codeID, captchaID, lang, token string) error
}

type Process struct {
	validateRequestTask ValidateRequestTask
	findCodeTask        FindCodeTask
	issueTokenTask      IssueTokenTask
	reserveGrantTask    ReserveGrantTask
}

func NewProcess(validateRequestTask ValidateRequestTask, findCodeTask FindCodeTask, issueTokenTask IssueTokenTask, reserveGrantTask ReserveGrantTask) *Process {
	return &Process{
		validateRequestTask: validateRequestTask,
		findCodeTask:        findCodeTask,
		issueTokenTask:      issueTokenTask,
		reserveGrantTask:    reserveGrantTask,
	}
}

func (p *Process) Process(ctx context.Context, code, lang, captchaID string) (string, error) {
	if err := p.validateRequestTask.Execute(code, lang, captchaID); err != nil {
		return "", err
	}

	codeID, err := p.findCodeTask.Execute(ctx, code)
	if err != nil {
		return "", err
	}

	token, err := p.issueTokenTask.Execute(ctx, captchaID, lang, codeID != "")
	if err != nil {
		return "", err
	}

	if err := p.reserveGrantTask.Execute(ctx, codeID, captchaID, lang, token); err != nil {
		return "", err
	}

	return token, nil
}
