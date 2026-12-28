package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ratelimit"
)

func request(h http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Api-Key", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// Ubi-Go is unreachable in these tests, so an allowed lookup answers 503.

func TestRateLimitSingle(t *testing.T) {
	h := newTestAPI(t, nil, ratelimit.New(2, 0), 0)
	const path = "/analyze/uplay/player"

	for range 2 {
		if w := request(h, http.MethodGet, path, "a", ""); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("within the limit: got %d, want 503", w.Code)
		}
	}
	w := request(h, http.MethodGet, path, "a", "")
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("over the limit: got %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After = %q, want 30", got)
	}
	if w := request(h, http.MethodGet, path, "b", ""); w.Code != http.StatusServiceUnavailable {
		t.Errorf("another key: got %d, want 503", w.Code)
	}
}

func TestRateLimitCountsBatchPlayers(t *testing.T) {
	h := newTestAPI(t, nil, ratelimit.New(2, 0), 0)
	w := request(h, http.MethodPost, "/analyze/uplay/batch", "a", `{"usernames":["p1","p2","p3","p4"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", w.Code)
	}

	var body struct{ Data []checkItem }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	limited := 0
	for _, item := range body.Data {
		if item.Code == http.StatusTooManyRequests {
			limited++
			if item.RetryAfter < 1 {
				t.Errorf("%s: retryAfter = %d", item.Username, item.RetryAfter)
			}
		}
	}
	if len(body.Data) != 4 || limited != 2 {
		t.Errorf("%d of %d limited, want 2 of 4", limited, len(body.Data))
	}
}

func TestBatchSizeCap(t *testing.T) {
	h := newTestAPI(t, nil, nil, 2)
	const path = "/analyze/uplay/batch"
	if w := request(h, http.MethodPost, path, "", `{"usernames":["p1","p2"]}`); w.Code != http.StatusOK {
		t.Errorf("at the cap: got %d, want 200", w.Code)
	}
	w := request(h, http.MethodPost, path, "", `{"usernames":["p1","p2","p3"]}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "at most 2") {
		t.Errorf("over the cap: got %d %s", w.Code, w.Body)
	}
}
