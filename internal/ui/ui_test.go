package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesShell(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/", "/ui/", "/ui/app.js", "/ui/tokens.css", "/ui/components.css"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), "sak-layout") || !strings.Contains(rec.Body.String(), "/ui/app.js") {
		t.Fatalf("shell = %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/../secret", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal = %d", rec.Code)
	}
}
