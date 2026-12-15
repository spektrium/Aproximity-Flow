package buildinfo

import "testing"

func TestOfferUsesFullCommit(t *testing.T) {
	previousSource, previousRevision := Source, Revision
	t.Cleanup(func() {
		Source, Revision = previousSource, previousRevision
	})
	Source = "https://github.com/spektrium/Aproximity-Flow/"
	Revision = "unknown"
	if Offer() != "https://github.com/spektrium/Aproximity-Flow" {
		t.Fatalf("short revision: %s", Offer())
	}
	Revision = "0123456789abcdef0123456789abcdef01234567"
	if Offer() != "https://github.com/spektrium/Aproximity-Flow/commit/0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("commit offer: %s", Offer())
	}
}
