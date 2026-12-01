package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// The viewer is vendored and served from the binary, with its license.
func TestVendoredOpenSeadragon(t *testing.T) {
	ts := testServer(t)
	js := do(t, "GET", ts.URL+"/vendor/openseadragon/openseadragon.min.js", nil)
	if js.StatusCode != http.StatusOK || !strings.Contains(js.Header.Get("Content-Type"), "javascript") {
		t.Fatalf("openseadragon.min.js: %d %s", js.StatusCode, js.Header.Get("Content-Type"))
	}
	head := make([]byte, 64)
	_, _ = js.Body.Read(head)
	if !strings.Contains(string(head), "openseadragon 5.0.1") {
		t.Errorf("not the pinned OpenSeadragon 5.0.1: %q", head)
	}
	lic := do(t, "GET", ts.URL+"/vendor/openseadragon/LICENSE.txt", nil)
	var b strings.Builder
	_, _ = io.Copy(&b, lic.Body)
	if lic.StatusCode != http.StatusOK || !strings.Contains(b.String(), "OpenSeadragon contributors") {
		t.Error("OpenSeadragon license missing")
	}
	insp := do(t, "GET", ts.URL+"/inspector.js", nil)
	var src strings.Builder
	_, _ = io.Copy(&src, insp.Body)
	if !strings.Contains(src.String(), `"./vendor/openseadragon/openseadragon.min.js"`) || !strings.Contains(src.String(), `drawer: "canvas"`) {
		t.Error("inspector.js must load the vendored viewer and use its canvas drawer")
	}
}
