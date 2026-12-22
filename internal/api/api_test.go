package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRateLimitUsesConnectionIP(t *testing.T) {
	for _, tc := range []struct {
		name    string
		initial string
		blocked string
		other   string
	}{
		{"IPv4", "192.0.2.1:1234", "192.0.2.1:5678", "192.0.2.2:1234"},
		{"IPv6", "[2001:db8::1]:1234", "[2001:db8::2]:5678", "[2001:db8:0:1::1]:1234"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(func() string { return "test-reason" }, false)
			for i := range 102 {
				req := httptest.NewRequest(http.MethodGet, "/no", nil)
				req.RemoteAddr = tc.initial
				want := http.StatusOK
				switch i {
				case 100:
					req.RemoteAddr = tc.blocked
					want = http.StatusTooManyRequests
				case 101:
					req.RemoteAddr = tc.other
				}
				for _, header := range []string{"X-Forwarded-For", "X-Real-IP", "True-Client-IP"} {
					req.Header.Set(header, fmt.Sprintf("203.0.113.%d", i+1))
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				require.Equal(t, want, w.Code, "request %d", i+1)
			}
		})
	}
}

func TestVersionRoute(t *testing.T) {
	getter := func() string { return "test-reason" }
	router := NewRouter(getter, false)

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, "expected status 200")

	var resp struct {
		Version string `json:"version"`
		Hash    string `json:"hash"`
		Build   string `json:"build"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp),
		"failed to unmarshal response")
}

func TestNoRoute(t *testing.T) {
	getter := func() string { return "test-reason" }
	router := NewRouter(getter, false)

	req := httptest.NewRequest(http.MethodGet, "/no", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, "expected status 200")

	var resp struct {
		Reason string `json:"reason"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp),
		"failed to unmarshal response")
	require.Equal(t, "test-reason", resp.Reason,
		"expected reason 'test-reason'")
}

func TestDebugProfilerRoute(t *testing.T) {
	getter := func() string { return "test-reason" }
	router := NewRouter(getter, true)

	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code,
		"expected status 200")
	require.NotEmpty(t, w.Body.Bytes(),
		"expected non-empty response body for /debug/pprof/")
}

func TestDebugProfilerRoute_Disabled(t *testing.T) {
	getter := func() string { return "test-reason" }
	router := NewRouter(getter, false)

	req := httptest.NewRequest("GET", "/debug/pprof/", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Should serve the error page (index.html or error.html), not a 404
	require.Equal(t, http.StatusNotFound, w.Code,
		"expected status 404 when debug is false")
	require.Contains(t, w.Body.String(), "Powered by",
		"expected error page content when debug is false")
}

func TestTimeoutMiddleware(t *testing.T) {
	getter := func() string { return "test-reason" }
	router := NewRouter(getter, false)

	// Add a slow route for testing
	router.Method("GET", "/slow",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(1500 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
			case <-r.Context().Done():
				// Context cancelled by timeout middleware
			}
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/slow", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusGatewayTimeout, w.Code,
		"expected status 504 due to timeout")
}
