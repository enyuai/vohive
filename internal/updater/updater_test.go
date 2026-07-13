package updater

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDecodeReleaseResponseRejectsNonSuccessStatus(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusForbidden,
		Body:       io.NopCloser(strings.NewReader(`{"message":"forbidden"}`)),
	}

	if _, err := decodeReleaseResponse(resp); err == nil {
		t.Fatal("decodeReleaseResponse() error = nil, want HTTP status error")
	}
}

func TestDecodeReleaseResponseDecodesRelease(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body: io.NopCloser(strings.NewReader(
			`{"tag_name":"v1.2.3","name":"release","body":"notes","assets":[]}`,
		)),
	}

	release, err := decodeReleaseResponse(resp)
	if err != nil {
		t.Fatalf("decodeReleaseResponse() error = %v", err)
	}
	if release.TagName != "v1.2.3" {
		t.Fatalf("TagName = %q, want v1.2.3", release.TagName)
	}
}
