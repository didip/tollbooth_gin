package tollbooth_gin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/didip/tollbooth/v9"
	"github.com/didip/tollbooth/v9/limiter"
	"github.com/gin-gonic/gin"
)

func newServer(t *testing.T, lmt *limiter.Limiter, hits *atomic.Int32) string {
	t.Helper()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/", LimitHandler(lmt), func(c *gin.Context) {
		hits.Add(1)
		c.String(http.StatusOK, "hello")
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv.URL
}

type response struct {
	status int
	body   string
	header http.Header
}

func get(t *testing.T, url, realIP string) response {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if realIP != "" {
		req.Header.Set("X-Real-IP", realIP)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response{status: resp.StatusCode, body: string(body), header: resp.Header}
}

func newLimiter() *limiter.Limiter {
	return tollbooth.NewLimiter(1, nil).
		SetMessage(`{"error":"slow down"}`).
		SetMessageContentType("application/json")
}

func TestLimitHandlerAllowsThenLimits(t *testing.T) {
	var hits atomic.Int32
	url := newServer(t, newLimiter(), &hits)

	first := get(t, url, "")
	if first.status != http.StatusOK || first.body != "hello" {
		t.Fatalf("first request: got %d %q, want 200 %q", first.status, first.body, "hello")
	}
	if got := first.header.Get("X-Rate-Limit-Limit"); got != "1.00" {
		t.Errorf("first request: X-Rate-Limit-Limit = %q, want %q", got, "1.00")
	}
	if got := first.header.Get("RateLimit-Limit"); got != "1" {
		t.Errorf("first request: RateLimit-Limit = %q, want %q", got, "1")
	}
	if got := first.header.Get("RateLimit-Remaining"); got != "0" {
		t.Errorf("first request: RateLimit-Remaining = %q, want %q", got, "0")
	}

	second := get(t, url, "")
	if second.status != http.StatusTooManyRequests {
		t.Fatalf("second request: status = %d, want %d", second.status, http.StatusTooManyRequests)
	}
	if second.body != `{"error":"slow down"}` {
		t.Errorf("second request: body = %q, want the limiter message", second.body)
	}
	if got := second.header.Get("Content-Type"); got != "application/json" {
		t.Errorf("second request: Content-Type = %q, want %q", got, "application/json")
	}
	if got := second.header.Get("RateLimit-Remaining"); got != "0" {
		t.Errorf("second request: RateLimit-Remaining = %q, want %q", got, "0")
	}

	if n := hits.Load(); n != 1 {
		t.Errorf("handler ran %d times, want 1", n)
	}
}

func TestLimitHandlerCallsOnLimitReached(t *testing.T) {
	var hits, rejected atomic.Int32
	lmt := newLimiter().SetOnLimitReached(func(http.ResponseWriter, *http.Request) {
		rejected.Add(1)
	})
	url := newServer(t, lmt, &hits)

	for range 3 {
		get(t, url, "")
	}

	if n := rejected.Load(); n != 2 {
		t.Errorf("OnLimitReached ran %d times, want 2", n)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("handler ran %d times, want 1", n)
	}
}

func TestLimitHandlerOverrideDefaultResponseWriter(t *testing.T) {
	var hits atomic.Int32
	lmt := newLimiter().
		SetOverrideDefaultResponseWriter(true).
		SetOnLimitReached(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("custom"))
		})
	url := newServer(t, lmt, &hits)

	get(t, url, "")
	second := get(t, url, "")

	if second.status != http.StatusServiceUnavailable || second.body != "custom" {
		t.Errorf("second request: got %d %q, want 503 %q", second.status, second.body, "custom")
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("handler ran %d times, want 1", n)
	}
}

func TestLimitHandlerLimitsEachIPSeparately(t *testing.T) {
	var hits atomic.Int32
	lmt := newLimiter().SetIPLookup(limiter.IPLookup{Name: "X-Real-IP"})
	url := newServer(t, lmt, &hits)

	if got := get(t, url, "10.0.0.1").status; got != http.StatusOK {
		t.Fatalf("first request from 10.0.0.1: status = %d, want 200", got)
	}
	if got := get(t, url, "10.0.0.1").status; got != http.StatusTooManyRequests {
		t.Fatalf("second request from 10.0.0.1: status = %d, want 429", got)
	}
	if got := get(t, url, "10.0.0.2").status; got != http.StatusOK {
		t.Fatalf("first request from 10.0.0.2: status = %d, want 200", got)
	}

	if n := hits.Load(); n != 2 {
		t.Errorf("handler ran %d times, want 2", n)
	}
}

func TestLimitHandlerDoesNotLimitWithoutIP(t *testing.T) {
	var hits atomic.Int32
	lmt := newLimiter().SetIPLookup(limiter.IPLookup{Name: "X-Real-IP"})
	url := newServer(t, lmt, &hits)

	for i := range 3 {
		if got := get(t, url, "").status; got != http.StatusOK {
			t.Fatalf("request %d without X-Real-IP: status = %d, want 200", i, got)
		}
	}
}

func TestLimitHandlerSkipsUnlimitedMethods(t *testing.T) {
	var hits atomic.Int32
	lmt := newLimiter().SetMethods([]string{http.MethodPost})
	url := newServer(t, lmt, &hits)

	for i := range 3 {
		if got := get(t, url, "").status; got != http.StatusOK {
			t.Fatalf("GET %d with only POST limited: status = %d, want 200", i, got)
		}
	}

	if n := hits.Load(); n != 3 {
		t.Errorf("handler ran %d times, want 3", n)
	}
}
