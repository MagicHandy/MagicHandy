package motion

import "testing"

func TestEdgeButtonFeedbackIsRelativeToTheFreshEntry(t *testing.T) {
	recent := []EdgePaceSample{{Before: 20, After: 28}}
	if a, b := SuggestedEdgeEntry(20, recent), SuggestedEdgeEntry(40, recent); a != 24 || b != 48 {
		t.Fatal(a, b)
	}
	if got := SuggestedEdgeEntry(20, []EdgePaceSample{{Before: 25, After: 15}, {Before: 20, After: 28}}); got >= 20 {
		t.Fatal(got)
	}
	if got := SuggestedEdgeEntry(32, nil); got != 32 {
		t.Fatal(got)
	}
}
