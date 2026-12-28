package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local) }
	return s, path
}

func call(t *testing.T, s *Server, method, path, body string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

// A made-up row for the test, not a figure from the IATA or IMDG lists.
const csvBody = "un,psn,class,subsidiary,pg,primary_label,source,air_edition,pax_limit,pax_unit,pax_pi,cao_limit,cao_unit,cao_pi,air_ehs_mark,sea_edition,sea_status,ems,marine_pollutant\n" +
	"1263,TEST LIQUID,3,,II,,fixture,IATA-67,5,L,P1,60,L,C1,no,IMDG-42-24,permitted,F-X,no\n"

const draft = `{"mode":"air","date":"2026-12-30","shipper":"S","consignee":"C","signatory":"N",
 "lines":[{"un":"UN1263","packages":2,"packagingType":"box","perPackage":"10","unit":"L"}]}`

func TestImportAssessIssueAndReload(t *testing.T) {
	s, path := testServer(t)
	if code, _, body := call(t, s, "POST", "/api/entries.csv", csvBody); code != 200 {
		t.Fatalf("import: %d %s", code, body)
	}
	if code, _, _ := call(t, s, "POST", "/api/entries.csv", csvBody); code != 400 {
		t.Error("importing the same row again must be refused")
	}
	code, out, body := call(t, s, "PUT", "/api/draft", draft)
	if code != 200 {
		t.Fatal(body)
	}
	a := out["assessment"].(map[string]any)
	if a["draft"] != false || a["aircraftType"] != "Cargo Aircraft Only" {
		t.Fatalf("10 L over a 5 L passenger limit must be CAO only and ready: %s", body)
	}
	if code, _, body := call(t, s, "POST", "/api/issue", `{"shipment":`+draft+`}`); code != 200 {
		t.Fatalf("issue: %s", body)
	}
	// A correction is held until the operator confirms, naming declaration 1.
	_, st, _ := call(t, s, "GET", "/api/state", "")
	entry := st["entries"].([]any)[0].(map[string]any)
	entry["psn"] = "TEST LIQUID, CORRECTED"
	raw, _ := json.Marshal(map[string]any{"entry": entry})
	code, out, _ = call(t, s, "PUT", "/api/entry", string(raw))
	if code != http.StatusConflict || len(out["affected"].([]any)) != 1 {
		t.Fatalf("want 409 naming no. 1, got %d %v", code, out)
	}
	// Download: file name has the number only.
	req := httptest.NewRequest("GET", "/api/issued/1", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ISSUED No. 1") || !strings.Contains(rec.Header().Get("Content-Disposition"), `dg-declaration-1.txt`) {
		t.Fatalf("download: %d %q %s", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "IATA Dangerous Goods Regulations, 67th edition") || !strings.Contains(rec.Body.String(), "Cargo Aircraft Only label") {
		t.Error("issued text lacks the edition or the CAO label")
	}
	// Restart: everything is still there.
	store2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s2 := NewServer(store2, ui)
	_, st2, _ := call(t, s2, "GET", "/api/state", "")
	if len(st2["issued"].([]any)) != 1 || len(st2["entries"].([]any)) != 1 || st2["draft"].(map[string]any)["shipper"] != "S" {
		t.Fatalf("state lost on restart: %v", st2)
	}
}

func TestIssueRefusedWhileDraft(t *testing.T) {
	s, _ := testServer(t)
	code, _, body := call(t, s, "POST", "/api/issue", `{"shipment":`+draft+`}`)
	if code != 400 || !strings.Contains(body, "not in this tool") {
		t.Fatalf("an empty list must block issue loudly: %d %s", code, body)
	}
	code, _, _ = call(t, s, "PUT", "/api/draft", `{"mode":"road"}`)
	if code != 400 {
		t.Error("an unknown mode was accepted")
	}
	code, _, _ = call(t, s, "GET", "/api/lookup?un=126", "")
	if code != 400 {
		t.Error("a malformed UN number was looked up")
	}
	code, out, _ := call(t, s, "GET", "/api/lookup?un=1263", "")
	if code != 200 || len(out["entries"].([]any)) != 0 {
		t.Error("lookup of a missing UN must answer with an empty list, not an error or a guess")
	}
}

func TestUIIsServedWithoutInlineStyles(t *testing.T) {
	s, _ := testServer(t)
	_, _, body := call(t, s, "GET", "/", "")
	_, st, _ := call(t, s, "GET", "/api/state", "")
	if lines, ok := st["declaration"].(map[string]any)["lines"].([]any); !ok || lines == nil {
		t.Error("an empty draft must send an empty line list, not null (the page cannot draw null)")
	}
	if !strings.Contains(body, "Content-Security-Policy") || strings.Contains(body, "style=") {
		t.Error("UI must carry the CSP and no inline styles")
	}
}
