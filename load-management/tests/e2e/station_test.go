package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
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
	code, body := call(t, "GET", "/station/connectors/"+connectorID, "")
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
		call(t, "PATCH", "/station/connectors/"+id, `{"available": true}`)
		call(t, "DELETE", "/station/connectors/"+id+"/session", "")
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

	code, body := call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 300}`)
	if code != http.StatusCreated || body["allocated_power_kw"].(float64) != 300 {
		t.Fatalf("first vehicle: %d %v", code, body)
	}

	call(t, "PUT", "/station/connectors/c3/session", `{"session_id": "s2", "requested_power_kw": 300}`)
	expectAllocated(t, "c1", 200)
	expectAllocated(t, "c3", 200)

	call(t, "PATCH", "/station/connectors/c3/session", `{"requested_power_kw": 40}`)
	expectAllocated(t, "c1", 300)
	expectAllocated(t, "c3", 40)

	if code, _ := call(t, "DELETE", "/station/connectors/c1/session", ""); code != http.StatusNoContent {
		t.Fatalf("disconnect: %d", code)
	}
	call(t, "PATCH", "/station/connectors/c3/session", `{"requested_power_kw": 300}`)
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

// A charger may send the same connect event twice: the second one only
// refreshes the demand (200), another session on the connector is a conflict.
func TestStartSessionIsIdempotent(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })

	if code, body := call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 300}`); code != http.StatusCreated {
		t.Fatalf("connect: %d %v", code, body)
	}
	code, body := call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 100}`)
	if code != http.StatusOK || body["requested_power_kw"].(float64) != 100 {
		t.Fatalf("retry: %d %v, want 200 with the new demand", code, body)
	}
	if code, _ := call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s2", "requested_power_kw": 100}`); code != http.StatusConflict {
		t.Fatalf("another session: %d, want 409", code)
	}
}

func TestListConnectors(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	call(t, "PUT", "/station/connectors/c3/session", `{"session_id": "s1", "requested_power_kw": 300}`)

	res, err := http.Get(baseURL + "/station/connectors")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var connectors []struct {
		ConnectorID      string `json:"connector_id"`
		AllocatedPowerKW int    `json:"allocated_power_kw"`
	}
	if err := json.NewDecoder(res.Body).Decode(&connectors); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %v", res.StatusCode, err)
	}

	got := map[string]int{}
	ids := []string{}
	for _, c := range connectors {
		got[c.ConnectorID] = c.AllocatedPowerKW
		ids = append(ids, c.ConnectorID)
	}
	if want := []string{"c1", "c2", "c3", "c4"}; fmt.Sprint(ids) != fmt.Sprint(want) {
		t.Fatalf("connectors %v, want %v in station order", ids, want)
	}
	if got["c3"] != 300 {
		t.Fatalf("c3 allocated %d kW, want 300", got["c3"])
	}
}

func TestFaultedConnector(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s1", "requested_power_kw": 300}`)
	call(t, "PUT", "/station/connectors/c3/session", `{"session_id": "s2", "requested_power_kw": 300}`)

	code, body := call(t, "PATCH", "/station/connectors/c1", `{"available": false}`)
	if code != http.StatusOK || body["status"] != "unavailable" {
		t.Fatalf("fault: %d %v", code, body)
	}
	expectAllocated(t, "c3", 300)

	if code, _ := call(t, "PUT", "/station/connectors/c1/session", `{"session_id": "s3", "requested_power_kw": 10}`); code != http.StatusConflict {
		t.Fatalf("start on faulted connector: %d, want 409", code)
	}
}

// Edge case: two vehicles plug in at the same moment. No priority is needed:
// events are applied one at a time, and the allocation does not depend on
// their order, so both get the same share.
func TestSimultaneousConnect(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, id := range []string{"c1", "c3"} {
		wg.Go(func() {
			body := fmt.Sprintf(`{"session_id": "s-%s", "requested_power_kw": 300}`, id)
			req, _ := http.NewRequest("PUT", baseURL+"/station/connectors/"+id+"/session", bytes.NewBufferString(body))
			if res, err := http.DefaultClient.Do(req); err == nil {
				codes[i] = res.StatusCode
				res.Body.Close()
			}
		})
	}
	wg.Wait()

	if codes[0] != http.StatusCreated || codes[1] != http.StatusCreated {
		t.Fatalf("connect: %v, want both 201", codes)
	}
	expectAllocated(t, "c1", 200)
	expectAllocated(t, "c3", 200)
}

// Edge case: a vehicle asks more than the station can give. It gets a reduced
// offer, not a refusal, and its offer rises as soon as power frees up.
func TestDemandAboveSupply(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	for _, id := range []string{"c1", "c3", "c4"} {
		call(t, "PUT", "/station/connectors/"+id+"/session", fmt.Sprintf(`{"session_id": "s-%s", "requested_power_kw": 300}`, id))
	}

	code, body := call(t, "PUT", "/station/connectors/c2/session", `{"session_id": "s-c2", "requested_power_kw": 300}`)
	if code != http.StatusCreated || body["allocated_power_kw"].(float64) != 100 {
		t.Fatalf("connect on a full station: %d %v, want 201 with 100 kW (400 kW / 4)", code, body)
	}

	call(t, "DELETE", "/station/connectors/c1/session", "")
	expectAllocated(t, "c2", 134) // 400 kW / 3, the leftover kW go in station order
}

func TestHTTPErrors(t *testing.T) {
	t.Cleanup(func() { disconnectAll(t) })
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"unknown connector", "PUT", "/station/connectors/zzz/session", `{"session_id": "s", "requested_power_kw": 10}`, http.StatusNotFound},
		{"negative power", "PUT", "/station/connectors/c1/session", `{"session_id": "s", "requested_power_kw": -5}`, http.StatusBadRequest},
		{"decimal power: only whole kW", "PUT", "/station/connectors/c1/session", `{"session_id": "s", "requested_power_kw": 7.4}`, http.StatusBadRequest},
		{"unknown field", "PUT", "/station/connectors/c1/session", `{"session_id": "s", "request_power_kw": 5}`, http.StatusBadRequest},
		{"missing requested power: would silently become 0 kW", "PUT", "/station/connectors/c1/session", `{"session_id": "s"}`, http.StatusBadRequest},
		{"missing session id", "PUT", "/station/connectors/c1/session", `{"requested_power_kw": 5}`, http.StatusBadRequest},
		{"missing availability", "PATCH", "/station/connectors/c1", `{}`, http.StatusBadRequest},
		{"malformed json", "PUT", "/station/connectors/c1/session", `{`, http.StatusBadRequest},
		{"demand without session", "PATCH", "/station/connectors/c1/session", `{"requested_power_kw": 5}`, http.StatusNotFound},
		{"disconnect is idempotent", "DELETE", "/station/connectors/c1/session", "", http.StatusNoContent},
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
