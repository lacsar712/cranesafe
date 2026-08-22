package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lacsar712/cranesafe/internal/web"
)

func TestEmbeddedUI(t *testing.T) {
	h := web.Handler()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if len(rec.Body.String()) < 50 {
		t.Fatal("expected html body")
	}
}
