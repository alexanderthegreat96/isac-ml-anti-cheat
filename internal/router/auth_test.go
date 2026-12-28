package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/anticheat"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/apikeys"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ratelimit"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ubi"
)

// newTestAPI points both upstreams at a closed port, so /health answers 503.
func newTestAPI(t *testing.T, keys KeyValidator, limiter *ratelimit.Limiter, maxBatch int) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("UBI_GO_URL", "127.0.0.1")
	t.Setenv("UBI_GO_PORT", "1")
	t.Setenv("ISAC_AI_SERVICE_URL", "http://127.0.0.1:1")
	cfg := config.AppConfig(nil)
	log := logging.New("test")
	return NewProcessorAPI(nil, ubi.NewClient(cfg), anticheat.NewClient(cfg, log), nil, 0, keys, limiter, maxBatch, false, log)
}

func serve(h http.Handler, method, path, key string) int {
	req := httptest.NewRequest(method, path, nil)
	if key != "" {
		req.Header.Set("X-Api-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code
}

func TestAPIKeyAuth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	store := apikeys.NewStore(path)
	h := newTestAPI(t, store, nil, 0)

	// An unknown platform answers 400 once a request gets past authentication.
	const analyze, batch = "/analyze/nope/player", "/analyze/nope/batch"

	if got := serve(h, http.MethodGet, analyze, "anything"); got != http.StatusUnauthorized {
		t.Errorf("no keys stored: got %d, want 401", got)
	}

	// Added while the server is running.
	created, err := store.Add("bot")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		method, path, key string
		want              int
	}{
		{http.MethodGet, analyze, "", http.StatusUnauthorized},
		{http.MethodGet, analyze, "wrong", http.StatusUnauthorized},
		{http.MethodGet, analyze, created.Key, http.StatusBadRequest},
		{http.MethodPost, batch, "", http.StatusUnauthorized},
		{http.MethodPost, batch, created.Key, http.StatusBadRequest},
		{http.MethodGet, "/nope", "", http.StatusUnauthorized},
		{http.MethodGet, "/health", "", http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		if got := serve(h, tt.method, tt.path, tt.key); got != tt.want {
			t.Errorf("%s %s with key %q: got %d, want %d", tt.method, tt.path, tt.key, got, tt.want)
		}
	}

	if err := store.Remove("bot"); err != nil {
		t.Fatal(err)
	}
	if got := serve(h, http.MethodGet, analyze, created.Key); got != http.StatusUnauthorized {
		t.Errorf("removed key: got %d, want 401", got)
	}

	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := serve(h, http.MethodGet, analyze, created.Key); got != http.StatusInternalServerError {
		t.Errorf("corrupt key file: got %d, want 500", got)
	}
}

func TestAPIKeyAuthDisabled(t *testing.T) {
	if got := serve(newTestAPI(t, nil, nil, 0), http.MethodGet, "/analyze/nope/player", ""); got != http.StatusBadRequest {
		t.Errorf("got %d, want 400", got)
	}
}
