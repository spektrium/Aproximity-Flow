package release

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSPDXUsesReleaseClock(t *testing.T) {
	t.Setenv("CREATED", "")
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	payload, err := SPDX("aproximity.dev/flow", "0.0.0-test", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		CreationInfo struct {
			Created string `json:"created"`
		} `json:"creationInfo"`
	}
	if err := json.Unmarshal(payload, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.CreationInfo.Created != "2023-11-14T22:13:20Z" {
		t.Fatalf("created = %s", doc.CreationInfo.Created)
	}
	if strings.Contains(string(payload), "signature") {
		t.Fatal("software SBOM must not claim a signature")
	}
}
