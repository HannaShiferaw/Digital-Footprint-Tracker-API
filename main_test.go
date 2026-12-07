package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "footprint.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	return store, path
}

func do(t *testing.T, mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func doKey(t *testing.T, mux http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	store, _ := newTestStore(t)
	rec := do(t, buildMux(store, ""), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("health body = %q, want it to say ok", rec.Body.String())
	}
}

func TestListSeeds(t *testing.T) {
	store, _ := newTestStore(t)
	rec := do(t, buildMux(store, ""), http.MethodGet, "/records", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", rec.Code)
	}
	var records []Record
	if err := json.NewDecoder(rec.Body).Decode(&records); err != nil {
		t.Fatalf("decode list failed: %v", err)
	}
	if len(records) != 4 {
		t.Fatalf("got %d seed records, want 4", len(records))
	}
}

func TestGetRecordAnd404(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodGet, "/records/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200", rec.Code)
	}
	var got Record
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode record failed: %v", err)
	}
	if got.Service != "Facebook" {
		t.Fatalf("got service %q, want Facebook", got.Service)
	}
	rec = do(t, mux, http.MethodGet, "/records/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing record status = %d, want 404", rec.Code)
	}
}

func TestCreateRecordAndPersistence(t *testing.T) {
	store, path := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodPost, "/records", `{"service":"Netflix","category":"entertainment","data_shared":"email, viewing history","risk":"low","date_added":"2024-02-01","notes":"Watching films."}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created Record
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created failed: %v", err)
	}
	if created.ID != "5" {
		t.Fatalf("created id = %q, want 5", created.ID)
	}
	// Reload from the same file: the new record must still be there.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if _, ok := reloaded.Record("5"); !ok {
		t.Fatalf("record 5 missing after reload")
	}
}

func TestCreateValidation(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	cases := []string{
		`{"category":"social","risk":"low"}`,
		`{"service":"X","risk":"low"}`,
		`{"service":"X","category":"social","risk":"huge"}`,
		`{"service":"X","category":"social","risk":"low","date_added":"10-03-2024"}`,
	}
	for _, body := range cases {
		rec := do(t, mux, http.MethodPost, "/records", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, want 400", body, rec.Code)
		}
	}
	rec := do(t, mux, http.MethodPost, "/records", `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON status = %d, want 400", rec.Code)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodPut, "/records/3", `{"service":"Spotify","category":"entertainment","data_shared":"email","risk":"medium","date_added":"2024-06-01","notes":"Changed risk."}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var updated Record
	if err := json.NewDecoder(rec.Body).Decode(&updated); err != nil {
		t.Fatalf("decode updated failed: %v", err)
	}
	if updated.Risk != "medium" {
		t.Fatalf("updated risk = %q, want medium", updated.Risk)
	}
	rec = do(t, mux, http.MethodPut, "/records/999", `{"service":"X","category":"social","risk":"low"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("update missing status = %d, want 404", rec.Code)
	}
	rec = do(t, mux, http.MethodDelete, "/records/3", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}
	rec = do(t, mux, http.MethodGet, "/records/3", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want 404", rec.Code)
	}
}

func TestSearchFilters(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodGet, "/records?risk=high", "")
	var records []Record
	if err := json.NewDecoder(rec.Body).Decode(&records); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("risk=high returned %d records, want 2", len(records))
	}
	rec = do(t, mux, http.MethodGet, "/records?category=email", "")
	if err := json.NewDecoder(rec.Body).Decode(&records); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(records) != 1 || records[0].Service != "Gmail" {
		t.Fatalf("category=email returned %+v, want only Gmail", records)
	}
	rec = do(t, mux, http.MethodGet, "/records?q=bank", "")
	if err := json.NewDecoder(rec.Body).Decode(&records); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(records) != 1 || records[0].Service != "MyBank App" {
		t.Fatalf("q=bank returned %+v, want only MyBank App", records)
	}
}

func TestExposures(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodGet, "/records/1/exposures", "")
	var exps []Exposure
	if err := json.NewDecoder(rec.Body).Decode(&exps); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(exps) != 1 {
		t.Fatalf("seed exposures for record 1 = %d, want 1", len(exps))
	}
	rec = do(t, mux, http.MethodPost, "/records/2/exposures", `{"date":"2025-01-20","description":"Phishing emails pretended to be from this service."}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add exposure status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	rec = do(t, mux, http.MethodGet, "/records/2/exposures", "")
	if err := json.NewDecoder(rec.Body).Decode(&exps); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(exps) != 1 {
		t.Fatalf("exposures for record 2 = %d, want 1", len(exps))
	}
	rec = do(t, mux, http.MethodPost, "/records/999/exposures", `{"date":"2025-01-20","description":"No such record."}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("exposure on missing record status = %d, want 404", rec.Code)
	}
	rec = do(t, mux, http.MethodPost, "/records/2/exposures", `{"date":"2025-01-20"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("exposure without description status = %d, want 400", rec.Code)
	}
	rec = do(t, mux, http.MethodGet, "/exposures", "")
	if err := json.NewDecoder(rec.Body).Decode(&exps); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(exps) != 2 {
		t.Fatalf("all exposures = %d, want 2", len(exps))
	}
}

func TestReport(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodGet, "/report", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("report status = %d, want 200", rec.Code)
	}
	var rep Report
	if err := json.NewDecoder(rec.Body).Decode(&rep); err != nil {
		t.Fatalf("decode report failed: %v", err)
	}
	if rep.TotalRecords != 4 {
		t.Fatalf("total records = %d, want 4", rep.TotalRecords)
	}
	if rep.ByRisk["high"] != 2 {
		t.Fatalf("high risk = %d, want 2", rep.ByRisk["high"])
	}
	if rep.ByCategory["social"] != 1 {
		t.Fatalf("social category = %d, want 1", rep.ByCategory["social"])
	}
	if rep.TotalExposures != 1 {
		t.Fatalf("total exposures = %d, want 1", rep.TotalExposures)
	}
	if len(rep.RecentExposure) != 1 {
		t.Fatalf("recent exposures = %d, want 1", len(rep.RecentExposure))
	}
}

func TestAuth(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "secret123")
	// No key: writes are refused.
	rec := doKey(t, mux, http.MethodPost, "/records", `{"service":"X","category":"social","risk":"low"}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("write without key status = %d, want 401", rec.Code)
	}
	// Wrong key: also refused.
	rec = doKey(t, mux, http.MethodPost, "/records", `{"service":"X","category":"social","risk":"low"}`, "wrong")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("write with wrong key status = %d, want 401", rec.Code)
	}
	// Right key: allowed.
	rec = doKey(t, mux, http.MethodPost, "/records", `{"service":"X","category":"social","risk":"low"}`, "secret123")
	if rec.Code != http.StatusCreated {
		t.Fatalf("write with right key status = %d, want 201", rec.Code)
	}
	// Reads stay open even with a key set.
	rec = doKey(t, mux, http.MethodGet, "/records", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("read without key status = %d, want 200", rec.Code)
	}
	// Delete needs the key too.
	rec = doKey(t, mux, http.MethodDelete, "/records/5", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("delete without key status = %d, want 401", rec.Code)
	}
	// And with no key configured at all, writes are open.
	openStore, _ := newTestStore(t)
	openMux := buildMux(openStore, "")
	rec = do(t, openMux, http.MethodPost, "/records", `{"service":"Y","category":"social","risk":"low"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("write with no key configured status = %d, want 201", rec.Code)
	}
}

func TestDeleteRecordRemovesItsExposures(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store, "")
	rec := do(t, mux, http.MethodDelete, "/records/1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}
	rec = do(t, mux, http.MethodGet, "/exposures", "")
	var exps []Exposure
	if err := json.NewDecoder(rec.Body).Decode(&exps); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(exps) != 0 {
		t.Fatalf("exposures after deleting record 1 = %d, want 0", len(exps))
	}
}
