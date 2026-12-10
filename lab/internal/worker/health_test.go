package worker

import (
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		health := NewHealth(5 * time.Second)
		check := func(step string, ready, live int) {
			t.Helper()
			for path, want := range map[string]int{"/ready": ready, "/live": live} {
				response := httptest.NewRecorder()
				health.Handler().ServeHTTP(response, httptest.NewRequest("GET", path, nil))
				if response.Code != want {
					t.Fatalf("%s: %s = %d, want %d", step, path, response.Code, want)
				}
			}
		}

		check("starting", 503, 200)
		health.Beat()
		check("after a beat", 200, 200)
		time.Sleep(16 * time.Second)
		check("silent", 200, 503)
	})
}
