package task

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	appErrors "github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/logic/errors"
	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/service/postgres"
)

func TestOpenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cv.pdf")
	if err := os.WriteFile(path, []byte("%PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	task := NewOpenFileTask(map[string]string{"pl": path})
	file, size, err := task.Execute("pl")
	if err != nil || size != 4 {
		t.Fatalf("open regular file: size=%d err=%v", size, err)
	}
	data, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || string(data) != "%PDF" {
		t.Fatalf("read file: data=%q err=%v", data, err)
	}
	if _, _, err := task.Execute("en"); err != appErrors.ErrUnsupportedLanguage {
		t.Fatalf("unsupported language: %v", err)
	}
	if _, _, err := NewOpenFileTask(map[string]string{"pl": path + ".missing"}).Execute("pl"); err != appErrors.ErrInternalServerError {
		t.Fatalf("missing file: %v", err)
	}
	if _, _, err := NewOpenFileTask(map[string]string{"pl": t.TempDir()}).Execute("pl"); err != appErrors.ErrInternalServerError {
		t.Fatalf("directory instead of file: %v", err)
	}
}

type fakeRedeemer struct {
	err error
}

func (f *fakeRedeemer) Redeem(_ context.Context, digest []byte, lang string) error {
	if len(digest) != 32 || lang != "pl" {
		return errors.New("unexpected redemption arguments")
	}
	return f.err
}

func TestRedeemTokenMapsGrantOutcomes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want error
	}{
		{},
		{err: postgres.ErrGrantExpired, want: appErrors.ErrCVExpired},
		{err: postgres.ErrGrantLanguage, want: appErrors.ErrUnsupportedLanguage},
		{err: errors.New("database unavailable"), want: appErrors.ErrInternalServerError},
	} {
		task, err := NewRedeemTokenTask(&fakeRedeemer{err: tc.err}, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
		if err != nil {
			t.Fatal(err)
		}
		err = task.Execute(context.Background(), "token", "pl")
		if err != tc.want {
			t.Fatalf("grant err %v: got %v; want %v", tc.err, err, tc.want)
		}
	}
}
