package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tesda-dual-training-enterprise-based/internal/ebet"
)

var fixedNow = func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ws.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui, fixedNow), path
}

func call(t *testing.T, srv *Server, method, target string, body any) (int, map[string]any, string) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, &buf))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func mustOK(t *testing.T, srv *Server, method, target string, body any) map[string]any {
	t.Helper()
	code, out, raw := call(t, srv, method, target, body)
	if code != http.StatusOK {
		t.Fatalf("%s %s = %d %s", method, target, code, raw)
	}
	return out
}

func setup(t *testing.T, srv *Server) {
	mustOK(t, srv, "POST", "/api/enterprise", map[string]string{"name": "Made-up Works"})
	mustOK(t, srv, "POST", "/api/agreement", map[string]any{
		"trainee": "Test Trainee", "birthDate": "2000-01-01", "enterprise": "EN-001", "type": "apprenticeship",
		"qualification": "Made-up NC III", "start": "2027-01-04", "end": "2027-12-31", "wageArea": "NCR",
		"wageClass": "general (non-agriculture)", "ratesText": "2027-01-04 566.25", "planText": "C1 | Shop work | 40 | 160",
	})
}

func TestEndToEndAllowanceThroughTheAPI(t *testing.T) {
	srv, path := newTestServer(t)
	setup(t, srv)
	mustOK(t, srv, "POST", "/api/attendance", map[string]any{"agreement": "AG-001", "date": "2027-01-04", "site": "plant", "hours": "8", "competency": "c1"})
	mustOK(t, srv, "POST", "/api/attendance", map[string]any{"agreement": "AG-001", "date": "2027-01-05", "site": "school", "hours": "4:00"})
	mustOK(t, srv, "POST", "/api/payment", map[string]any{"agreement": "AG-001", "periodFrom": "2027-01-01", "periodTo": "2027-01-15", "amount": "849.38", "paidOn": "2027-01-16"})
	res := mustOK(t, srv, "GET", "/api/allowance?agreement=AG-001&from=2027-01-01&to=2027-01-15", nil)
	// 566.25 + 566.25 / 2 = 849.375, rounded up: 849.38
	if res["required"].(float64) != 84938 || res["status"] != "paid" || res["draft"] != true {
		t.Fatalf("allowance %v %v %v", res["required"], res["status"], res["headline"])
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"recordedAt": "2027-03-01T09:00:00Z"`) {
		t.Error("recording time not stamped by the tool")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
}

func TestMisplacedCommaIsRefusedAndNothingSaved(t *testing.T) {
	srv, path := newTestServer(t)
	setup(t, srv)
	before, _ := os.ReadFile(path)
	code, out, _ := call(t, srv, "POST", "/api/payment", map[string]any{"agreement": "AG-001", "periodFrom": "2027-01-01", "periodTo": "2027-01-15", "amount": "1,5", "paidOn": "2027-01-16"})
	if code != http.StatusBadRequest || !strings.Contains(out["error"].(string), `"1,5"`) {
		t.Fatalf("%d %v", code, out)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("a refused write changed the file")
	}
	if code, _, _ := call(t, srv, "POST", "/api/payment", map[string]any{"agreement": "AG-001", "surprise": 1}); code != http.StatusBadRequest {
		t.Error("an unknown field was accepted")
	}
}

func TestAgreementFormRoundTrips(t *testing.T) {
	srv, _ := newTestServer(t)
	setup(t, srv)
	st := mustOK(t, srv, "GET", "/api/state", nil)
	a := st["agreements"].([]any)[0].(map[string]any)
	// What the tool pre-fills into the edit form must read back unchanged.
	mustOK(t, srv, "POST", "/api/agreement", map[string]any{
		"id": "AG-001", "reason": "typo", "trainee": a["trainee"], "birthDate": a["birthDate"], "enterprise": a["enterprise"],
		"type": a["type"], "qualification": a["qualification"], "start": a["start"], "end": a["end"], "wageArea": a["wageArea"],
		"wageClass": a["wageClass"], "allowanceDays": a["allowanceDays"], "ratesText": a["ratesText"], "planText": a["planText"],
	})
	st = mustOK(t, srv, "GET", "/api/state", nil)
	b := st["agreements"].([]any)[0].(map[string]any)
	if b["ratesText"] != a["ratesText"] || b["planText"] != a["planText"] || b["revisions"].(float64) != 2 {
		t.Errorf("round trip changed the agreement: %v -> %v", a["planText"], b["planText"])
	}
}

func TestDamagedOrEmptyFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"empty.json": "", "cut.json": `{"version":1,"agreements":[{"id":"AG`, "null.json": "null", "bare.json": "{}"} {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(body), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s opened", name)
		}
	}
	srv, path := newTestServer(t)
	setup(t, srv)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	store.Read(func(ws *ebet.Workspace) { n = len(ws.Current()) })
	if n != 1 {
		t.Errorf("reopened with %d agreements", n)
	}
}

func TestMonitoringCSVAndClaim(t *testing.T) {
	srv, _ := newTestServer(t)
	setup(t, srv)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("GET", "/api/monitoring.csv?from=2027-01-01&to=2027-01-31", nil))
	disp := rec.Header().Get("Content-Disposition")
	if rec.Code != 200 || strings.Contains(disp, "Trainee") || !strings.Contains(rec.Body.String(), "WORKING LAYOUT OF THIS TOOL") {
		t.Fatalf("%d %s %s", rec.Code, disp, rec.Body.String())
	}
	if code, out, _ := call(t, srv, "GET", "/api/claim?year=2027&directLabor=", nil); code != 400 || !strings.Contains(out["error"].(string), "direct labour") {
		t.Errorf("claim without direct labour: %d %v", code, out)
	}
	if code, _, _ := call(t, srv, "GET", "/api/claim?year=2027&directLabor=1,00,000", nil); code != 200 {
		t.Error("Indian grouping refused")
	}
}
