package cv_codes

import (
	"context"
	"testing"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
)

type validEventID struct{}

func (validEventID) Execute(string) error { return nil }

type validEventPage struct{}

func (validEventPage) Execute(int, int) error { return nil }

type eventListStub struct{}

func (eventListStub) Execute(context.Context, string, int, int) ([]data.CVCodeEvent, error) {
	return []data.CVCodeEvent{{ID: 4}, {ID: 3}, {ID: 2}}, nil
}

type eventCountStub struct{}

func (eventCountStub) Execute(context.Context, string) (int, error) { return 5, nil }

func TestEventsPageIncludesTotalForDescendingNumbers(t *testing.T) {
	process := NewEventsProcess(validEventID{}, validEventPage{}, eventListStub{}, eventCountStub{})
	page, err := process.Process(context.Background(), "code-id", 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != 4 || page.NextOffset == nil || *page.NextOffset != 3 || page.Total == nil || *page.Total != 5 {
		t.Fatalf("unexpected event page: items=%d next=%v total=%v", len(page.Items), page.NextOffset, page.Total)
	}
}
