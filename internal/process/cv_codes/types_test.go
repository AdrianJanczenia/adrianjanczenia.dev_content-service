package cv_codes

import "testing"

func TestPageHasNextOnlyWhenMoreRowsExist(t *testing.T) {
	full := page([]int{1, 2}, 2, 0)
	if full.NextOffset != nil {
		t.Fatal("exact page must not claim another page")
	}
	more := page([]int{1, 2, 3}, 2, 4)
	if len(more.Items) != 2 || more.NextOffset == nil || *more.NextOffset != 6 {
		t.Fatal("next page cursor is incorrect")
	}
}
