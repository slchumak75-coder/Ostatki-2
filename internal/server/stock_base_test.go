package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/slchumak75-sketch/Ostatki-2/internal/model"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

func TestStockBaseReplacePersistsThreeFieldsAndSupportsHistory(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := New(false)
	app.SetSaveDir(t.TempDir())
	workbookPath := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	if err := app.LoadWorkbookFromPath(workbookPath); err != nil {
		t.Fatalf("load statement workbook: %v", err)
	}
	handler := app.Handler()

	getHistory := func() actionHistorySnapshot {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/action-history", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET action-history: %d %s", rec.Code, rec.Body.String())
		}
		var snap actionHistorySnapshot
		if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
			t.Fatalf("decode action-history: %v", err)
		}
		return snap
	}
	applyHistory := func(snap actionHistorySnapshot) {
		t.Helper()
		body, err := json.Marshal(snap)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/action-history", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("POST action-history: %d %s", rec.Code, rec.Body.String())
		}
	}

	before := getHistory()
	target := app.wb.Items[len(app.wb.Items)/2]
	body, err := json.Marshal(stockBaseReplaceRequest{ExcelRow: target.ExcelRow, CatalogID: 13})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/stock-base/replace", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("replace with in-stock item: %d %s", rec.Code, rec.Body.String())
	}
	var env stateEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode replacement state: %v", err)
	}
	const wantName, wantSKU = "Держатель для водяного насоса-насадки д/дрели", "2609200253"
	const wantPrice = 33.18
	assertReplaced := func(items []model.RawItem) {
		t.Helper()
		idx := findWorkbookItemIndex(&model.WorkbookData{Items: items}, target.ExcelRow)
		if idx < 0 {
			t.Fatalf("Excel row %d not found", target.ExcelRow)
		}
		item := items[idx]
		if item.Name != wantName || item.SKU != wantSKU || item.PurchasePrice != wantPrice {
			t.Fatalf("replacement fields differ: name=%q sku=%q price=%v", item.Name, item.SKU, item.PurchasePrice)
		}
	}
	assertReplaced(app.wb.Items)
	foundReportItem := false
	for _, item := range env.Report.Items {
		if item.ExcelRow == target.ExcelRow {
			foundReportItem = true
			if item.Name != wantName || item.SKU != wantSKU || item.PurchasePrice != wantPrice {
				t.Fatalf("report replacement fields differ: %+v", item)
			}
			break
		}
	}
	if !foundReportItem {
		t.Fatalf("replacement row %d missing from response report", target.ExcelRow)
	}
	parsed, err := xlsx.ParseBytes(app.rawXLSX, "replaced.xlsx")
	if err != nil {
		t.Fatalf("updated source workbook is invalid: %v", err)
	}
	assertReplaced(parsed.Items)
	after := getHistory()
	if got := after.StockBaseSubs[target.ExcelRow]; got.OriginalSKU != target.SKU || got.CurrentSKU != wantSKU || got.OriginalPrice != target.PurchasePrice || got.CurrentPrice != wantPrice {
		t.Fatalf("history snapshot lost product replacement: %+v", got)
	}

	// A catalog row with warehouse_all == 0 must never be accepted as a substitute.
	invalidBody, _ := json.Marshal(stockBaseReplaceRequest{ExcelRow: target.ExcelRow, CatalogID: 2})
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodPost, "/api/stock-base/replace", bytes.NewReader(invalidBody)))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("zero-stock catalog item must be rejected, got %d: %s", invalid.Code, invalid.Body.String())
	}
	assertReplaced(app.wb.Items)

	applyHistory(before)
	if idx := findWorkbookItemIndex(app.wb, target.ExcelRow); idx < 0 || app.wb.Items[idx].SKU != target.SKU || app.wb.Items[idx].PurchasePrice != target.PurchasePrice || app.wb.Items[idx].Name != target.Name {
		t.Fatalf("undo did not restore original SKU, price, and name")
	}
	parsed, err = xlsx.ParseBytes(app.rawXLSX, "undo.xlsx")
	if err != nil {
		t.Fatalf("undone workbook is invalid: %v", err)
	}
	if idx := findWorkbookItemIndex(parsed, target.ExcelRow); idx < 0 || parsed.Items[idx].SKU != target.SKU || parsed.Items[idx].PurchasePrice != target.PurchasePrice || parsed.Items[idx].Name != target.Name {
		t.Fatalf("undo did not restore original XLSX cells")
	}

	applyHistory(after)
	assertReplaced(app.wb.Items)
}

func TestStockBaseCatalogEndpoint(t *testing.T) {
	app := New(false)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock-base/catalog", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET stock-base catalog: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []xlsx.StockBaseItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode stock-base catalog: %v", err)
	}
	if len(payload.Items) < 28000 {
		t.Fatalf("expected complete stock catalog, received %d rows", len(payload.Items))
	}
	byID := make(map[int]xlsx.StockBaseItem, len(payload.Items))
	for _, item := range payload.Items {
		byID[item.ID] = item
	}
	if item := byID[2]; item.Available || item.WarehouseAll != "0" {
		t.Fatalf("warehouse_all == 0 must be unavailable: %+v", item)
	}
	if item := byID[13]; !item.Available || item.WarehouseAll != "10 дней" {
		t.Fatalf("nonzero warehouse_all must be available: %+v", item)
	}
}
