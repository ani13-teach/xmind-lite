package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestOfflineEngineAndAttributionAssets(t *testing.T) {
	a := testApp()
	for _, name := range []string{"engine.js", "engine-bridge.js", "content.js", "THIRD_PARTY_LICENSES.txt"} {
		w := perform(a, http.MethodGet, "/"+name, nil, "", nil)
		if w.Code != 200 {
			t.Fatalf("missing embedded asset %s: %d", name, w.Code)
		}
		mime := w.Header().Get("Content-Type")
		if strings.HasSuffix(name, ".txt") {
			if !strings.HasPrefix(mime, "text/plain") || !strings.Contains(w.Body.String(), "Permission is hereby granted") {
				t.Fatal("license omitted or wrong mime")
			}
		} else if !strings.HasPrefix(mime, "text/javascript") {
			t.Fatal("wrong script mime", mime)
		}
	}
	w := perform(a, http.MethodGet, "/engine.js", nil, "", nil)
	if !strings.Contains(w.Body.String(), "simple-mind-map@0.14.0-fix.3") {
		t.Fatal("engine version missing")
	}
	for _, forbidden := range []string{"'unsafe-eval'", "https://cdn.", "http://cdn."} {
		if strings.Contains(w.Header().Get("Content-Security-Policy"), forbidden) {
			t.Fatal("CSP weakened")
		}
	}
}
