package cv_state

type IssueStatus string

const (
	Issued              IssueStatus = "issued"
	Reused              IssueStatus = "reused"
	Collision           IssueStatus = "collision"
	CaptchaNotFound     IssueStatus = "not_found"
	CaptchaNotSolved    IssueStatus = "not_solved"
	InvalidCode         IssueStatus = "invalid_code"
	NoTriesLeft         IssueStatus = "no_tries"
	UnsupportedLanguage IssueStatus = "unsupported_language"
	InvalidIssueState   IssueStatus = "invalid_state"
)
