package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

// call sends a request and decodes the JSON answer (if any).
func call(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, baseURL+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if len(raw) > 0 && json.Unmarshal(raw, &out) != nil {
		t.Fatalf("%s %s: invalid JSON %q", method, path, raw)
	}
	return res.StatusCode, out
}

func expectAllocated(t *testing.T, connectorID string, want int) {
	t.Helper()
	code, body := call(t, "GET", "/connectors/"+connectorID, "")
	if code != http.StatusOK {
		t.Fatalf("GET connector %s: %d %v", connectorID, code, body)
	}
	if got := int(body["allocated_power_kw"].(float64)); got != want { // JSON numbers decode as float64
		t.Fatalf("%s: allocated %d kW, want %d kW", connectorID, got, want)
	}
}

// disconnectAll leaves the shared station empty for the next test.
func disconnectAll(t *testing.T) {
	for _, id := range []string{"c1", "c2", "c3", "c4"} {
		call(t, "PUT", "/connectors/"+id+"/availability", `{"available": true}`)
		call(t, "DELETE", "/connectors/"+id+"/session", "")
	}
}

func TestHealth(t *testing.T) {
	if code, body := call(t, "GET", "/health", ""); code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health: %d %v", code, body)
	}
}

func TestRouter(t *testing.T) {
	t.Run("any origin may call the API (CORS)", func(t *testing.T) {
		res, err := http.Get(baseURL + "/health")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if got := res.Header.Get("Access-Control-Allow-Origin"); got != "*" {
			t.Fatalf("Access-Control-Allow-Origin = %q, want *", got)
		}
	})

	t.Run("unknown route: JSON 404", func(t *testing.T) {
		code, body := call(t, "GET", "/nope", "")
		if code != http.StatusNotFound || body["code"] != "PAGE_NOT_FOUND" {
			t.Fatalf("unknown route: %d %v", code, body)
		}
	})
}

func TestChargingScenario(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	begin := time.Now()

	code, body := call(t, "POST", "/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 300}`)
	if code != http.StatusCreated || body["allocated_power_kw"].(float64) != 300 {
		t.Fatalf("first vehicle: %d %v", code, body)
	}

	call(t, "POST", "/connectors/c3/session", `{"session_id": "s2", "requested_power_kw": 300}`)
	expectAllocated(t, "c1", 200)
	expectAllocated(t, "c3", 200)

	call(t, "PUT", "/connectors/c3/session/demand", `{"requested_power_kw": 40}`)
	expectAllocated(t, "c1", 300)
	expectAllocated(t, "c3", 40)

	if code, _ := call(t, "DELETE", "/connectors/c1/session", ""); code != http.StatusNoContent {
		t.Fatalf("disconnect: %d", code)
	}
	call(t, "PUT", "/connectors/c3/session/demand", `{"requested_power_kw": 300}`)
	expectAllocated(t, "c3", 300)

	if elapsed := time.Since(begin); elapsed > time.Second {
		t.Fatalf("scenario took %s, each reaction must be well under 1 s", elapsed)
	}

	code, st := call(t, "GET", "/station", "")
	if code != http.StatusOK || st["total_allocated_kw"].(float64) != 300 ||
		st["available_power_kw"].(float64) != 100 || len(st["connectors"].([]any)) != 4 {
		t.Fatalf("station: %d %v", code, st)
	}
}

func TestFaultedConnector(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	call(t, "POST", "/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 300}`)
	call(t, "POST", "/connectors/c3/session", `{"session_id": "s2", "requested_power_kw": 300}`)

	code, body := call(t, "PUT", "/connectors/c1/availability", `{"available": false}`)
	if code != http.StatusOK || body["status"] != "unavailable" {
		t.Fatalf("fault: %d %v", code, body)
	}
	expectAllocated(t, "c3", 300)

	if code, _ := call(t, "POST", "/connectors/c1/session", `{"session_id": "s3", "requested_power_kw": 10}`); code != http.StatusConflict {
		t.Fatalf("start on faulted connector: %d, want 409", code)
	}
}

func TestHTTPErrors(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"unknown connector", "POST", "/connectors/zzz/session", `{"session_id": "s", "requested_power_kw": 10}`, http.StatusNotFound},
		{"negative power", "POST", "/connectors/c1/session", `{"session_id": "s", "requested_power_kw": -5}`, http.StatusBadRequest},
		{"decimal power: only whole kW", "POST", "/connectors/c1/session", `{"session_id": "s", "requested_power_kw": 7.4}`, http.StatusBadRequest},
		{"unknown field", "POST", "/connectors/c1/session", `{"session_id": "s", "request_power_kw": 5}`, http.StatusBadRequest},
		{"malformed json", "POST", "/connectors/c1/session", `{`, http.StatusBadRequest},
		{"demand without session", "PUT", "/connectors/c1/session/demand", `{"requested_power_kw": 5}`, http.StatusNotFound},
		{"disconnect is idempotent", "DELETE", "/connectors/c1/session", "", http.StatusNoContent},
		{"unknown route", "GET", "/nope", "", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, body := call(t, tc.method, tc.path, tc.body); code != tc.want {
				t.Fatalf("got %d (%v), want %d", code, body, tc.want)
			}
		})
	}
}
