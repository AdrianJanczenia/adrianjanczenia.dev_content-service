package task

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/process/cv_codes"
)

func TestValidateCreate(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	validator := NewValidateCreateTask(func() time.Time { return now })
	max := 2
	expires := now.Add(time.Hour)
	valid := cv_codes.CreateInput{
		Code: "My_Code-2026", Note: "Recruiter", MaxDownloads: &max,
		ExpiresAt: &expires, ActorID: "2ea450dd-9772-4f88-86a2-e821b6b72b72",
	}
	if err := validator.Execute(valid); err != nil {
		t.Fatalf("valid code rejected: %v", err)
	}
	valid.Code = "Ab-4"
	if err := validator.Execute(valid); err != nil {
		t.Fatalf("four-character code rejected: %v", err)
	}
	valid.Code = "My_Code-2026"
	tests := []struct {
		name   string
		change func(*cv_codes.CreateInput)
	}{
		{"invalid actor", func(v *cv_codes.CreateInput) { v.ActorID = "owner" }},
		{"short code", func(v *cv_codes.CreateInput) { v.Code = "Ab3" }},
		{"space in code", func(v *cv_codes.CreateInput) { v.Code = "has space" }},
		{"zero limit", func(v *cv_codes.CreateInput) { n := 0; v.MaxDownloads = &n }},
		{"expired", func(v *cv_codes.CreateInput) { past := now.Add(-time.Second); v.ExpiresAt = &past }},
		{"long note", func(v *cv_codes.CreateInput) { v.Note = strings.Repeat("a", 1001) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := valid
			test.change(&input)
			if err := validator.Execute(input); err != cv_codes.ErrInvalidInput {
				t.Fatalf("got %v, want invalid input", err)
			}
		})
	}
}

func TestPrepareCode(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	prepare, err := NewPrepareCodeTask(key)
	if err != nil {
		t.Fatal(err)
	}
	custom, digest1, err := prepare.Execute("Recruiter-2026")
	if err != nil || custom != "Recruiter-2026" || len(digest1) != 32 {
		t.Fatal("custom code preparation failed")
	}
	_, digest2, err := prepare.Execute("Recruiter-2026")
	if err != nil || !bytes.Equal(digest1, digest2) {
		t.Fatal("same code must have the same digest")
	}
	if bytes.Contains(digest1, []byte(custom)) {
		t.Fatal("digest contains plaintext code")
	}
	generated1, _, err := prepare.Execute("")
	if err != nil {
		t.Fatal(err)
	}
	generated2, _, err := prepare.Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if generated1 == generated2 || !strings.HasPrefix(generated1, "CV-") || !customCodePattern.MatchString(generated1) {
		t.Fatal("generated codes must be distinct and valid")
	}
}
