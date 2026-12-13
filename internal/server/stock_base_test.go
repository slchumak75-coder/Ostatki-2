package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/slchumak75-sketch/Ostatki-2/internal/model"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

func TestStockBaseReplaceUpdatesBarcodeAndSupportsHistory(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := New(false)
	app.SetSaveDir(t.TempDir())
	const replacementBarcode = "0460007654321"
	app.stockBaseMu.Lock()
	app.stockBaseItems = []xlsx.StockBaseItem{
		{ID: 2, Name: "Нулевой остаток", VendorCode: "ZERO", Barcode: "0000000000002", WarehouseAll: "0", Available: false},
		{ID: 13, Name: "Держатель для водяного насоса-насадки д/дрели", VendorCode: "2609200253", Barcode: replacementBarcode, PriceWholesale: 33.18, WarehouseAll: "10 дней", Available: true},
	}
	app.stockBaseFileName = "test-base.xlsx"
	app.stockBaseCatalogLoaded = true
	app.stockBaseMu.Unlock()
	workbookPath := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	sourceWorkbook, rawWorkbook, err := xlsx.ReadFile(workbookPath)
	if err != nil {
		t.Fatalf("read statement workbook: %v", err)
	}
	const barcodeCol = 49 // AW, immediately after the 37 monthly columns in this fixture.
	barcode := "0460001234567"
	var target model.RawItem
	for _, item := range sourceWorkbook.Items {
		if xlsx.IsTDKomplektSupplier(item.Supplier) {
			target = item
			break
		}
	}
	if target.ExcelRow == 0 {
		t.Fatal("statement fixture has no ТД Комплект supplier row")
	}
	targetRow := target.ExcelRow
	rawWorkbook, err = xlsx.WriteCellOverridesLossless(rawWorkbook,
		map[int]map[int]string{barcodeCol: {7: "Код", targetRow: barcode}}, nil)
	if err != nil {
		t.Fatalf("add barcode fixture cells: %v", err)
	}
	if err := app.LoadWorkbookFromBytes(rawWorkbook, filepath.Base(workbookPath)); err != nil {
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
	targetIndex := findWorkbookItemIndex(app.wb, targetRow)
	if targetIndex < 0 {
		t.Fatalf("ТД Комплект row %d disappeared after loading the statement", targetRow)
	}
	target = app.wb.Items[targetIndex]
	if target.Barcode != barcode || app.wb.BarcodeCol != barcodeCol {
		t.Fatalf("barcode fixture not loaded: row=%d barcode=%q column=%d", target.ExcelRow, target.Barcode, app.wb.BarcodeCol)
	}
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
		if item.Name != wantName || item.SKU != wantSKU || item.Barcode != replacementBarcode || item.PurchasePrice != wantPrice {
			t.Fatalf("replacement fields differ: name=%q sku=%q barcode=%q price=%v", item.Name, item.SKU, item.Barcode, item.PurchasePrice)
		}
	}
	assertReplaced(app.wb.Items)
	foundReportItem := false
	for _, item := range env.Report.Items {
		if item.ExcelRow == target.ExcelRow {
			foundReportItem = true
			if item.Name != wantName || item.SKU != wantSKU || item.Barcode != replacementBarcode || item.PurchasePrice != wantPrice {
				t.Fatalf("report replacement fields differ: %+v", item)
			}
			break
		}
	}
	if !foundReportItem {
		t.Fatalf("replacement row %d missing from response report", target.ExcelRow)
	}
	if !env.StockBaseReplacements[target.ExcelRow] {
		t.Fatalf("replacement state did not mark row %d as substituted: %+v", target.ExcelRow, env.StockBaseReplacements)
	}
	parsed, err := xlsx.ParseBytes(app.rawXLSX, "replaced.xlsx")
	if err != nil {
		t.Fatalf("updated source workbook is invalid: %v", err)
	}
	assertReplaced(parsed.Items)
	after := getHistory()
	if got := after.StockBaseSubs[target.ExcelRow]; got.OriginalSKU != target.SKU || got.CurrentSKU != wantSKU || got.OriginalBarcode != barcode || got.CurrentBarcode != replacementBarcode || got.OriginalPrice != target.PurchasePrice || got.CurrentPrice != wantPrice {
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

	otherSupplierIndex := -1
	for i, item := range app.wb.Items {
		if !xlsx.IsTDKomplektSupplier(item.Supplier) {
			otherSupplierIndex = i
			break
		}
	}
	if otherSupplierIndex < 0 {
		t.Fatal("statement fixture has no row for another supplier")
	}
	otherSupplier := app.wb.Items[otherSupplierIndex]
	otherBody, _ := json.Marshal(stockBaseReplaceRequest{ExcelRow: otherSupplier.ExcelRow, CatalogID: 13})
	otherResponse := httptest.NewRecorder()
	handler.ServeHTTP(otherResponse, httptest.NewRequest(http.MethodPost, "/api/stock-base/replace", bytes.NewReader(otherBody)))
	if otherResponse.Code != http.StatusBadRequest {
		t.Fatalf("replacement for a non-ТД Комплект supplier must be rejected, got %d: %s", otherResponse.Code, otherResponse.Body.String())
	}
	if got := app.wb.Items[otherSupplierIndex]; got.SKU != otherSupplier.SKU || got.Name != otherSupplier.Name || got.PurchasePrice != otherSupplier.PurchasePrice {
		t.Fatalf("rejected non-ТД Комплект replacement modified the row: before=%+v after=%+v", otherSupplier, got)
	}

	applyHistory(before)
	if idx := findWorkbookItemIndex(app.wb, target.ExcelRow); idx < 0 || app.wb.Items[idx].SKU != target.SKU || app.wb.Items[idx].Barcode != barcode || app.wb.Items[idx].PurchasePrice != target.PurchasePrice || app.wb.Items[idx].Name != target.Name {
		t.Fatalf("undo did not restore original SKU, barcode, price, and name")
	}
	parsed, err = xlsx.ParseBytes(app.rawXLSX, "undo.xlsx")
	if err != nil {
		t.Fatalf("undone workbook is invalid: %v", err)
	}
	if idx := findWorkbookItemIndex(parsed, target.ExcelRow); idx < 0 || parsed.Items[idx].SKU != target.SKU || parsed.Items[idx].Barcode != barcode || parsed.Items[idx].PurchasePrice != target.PurchasePrice || parsed.Items[idx].Name != target.Name {
		t.Fatalf("undo did not restore original XLSX cells")
	}

	applyHistory(after)
	assertReplaced(app.wb.Items)

	// A name-only replacement also needs a visible marker, even when its SKU,
	// barcode and price happen to equal the values already in the statement.
	applyHistory(before)
	app.stockBaseMu.Lock()
	app.stockBaseItems = append(app.stockBaseItems, xlsx.StockBaseItem{
		ID: 14, Name: "Альтернативное название того же товара", VendorCode: target.SKU,
		Barcode: barcode, PriceWholesale: target.PurchasePrice, WarehouseAll: "1", Available: true,
	})
	app.stockBaseMu.Unlock()
	nameOnlyBody, _ := json.Marshal(stockBaseReplaceRequest{ExcelRow: target.ExcelRow, CatalogID: 14})
	nameOnlyResponse := httptest.NewRecorder()
	handler.ServeHTTP(nameOnlyResponse, httptest.NewRequest(http.MethodPost, "/api/stock-base/replace", bytes.NewReader(nameOnlyBody)))
	if nameOnlyResponse.Code != http.StatusOK {
		t.Fatalf("name-only replacement: %d %s", nameOnlyResponse.Code, nameOnlyResponse.Body.String())
	}
	var nameOnlyEnv stateEnvelope
	if err := json.Unmarshal(nameOnlyResponse.Body.Bytes(), &nameOnlyEnv); err != nil {
		t.Fatalf("decode name-only replacement state: %v", err)
	}
	if !nameOnlyEnv.StockBaseReplacements[target.ExcelRow] {
		t.Fatalf("name-only replacement did not mark row %d: %+v", target.ExcelRow, nameOnlyEnv.StockBaseReplacements)
	}
	applyHistory(before)
	app.mu.RLock()
	stillMarked := app.buildStateEnvelopeLocked().StockBaseReplacements[target.ExcelRow]
	app.mu.RUnlock()
	if stillMarked {
		t.Fatalf("undo retained the stock-base replacement marker for row %d", target.ExcelRow)
	}
	applyHistory(after)
	assertReplaced(app.wb.Items)
}

func TestStockBaseCatalogEndpoint(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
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

func TestStockBaseStatusEndpointTracksUploadedFileAcrossRestart(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saveDir := t.TempDir()
	app := New(false)
	app.SetSaveDir(saveDir)
	handler := app.Handler()
	getStatus := func(h http.Handler) (bool, string, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock-base/status", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET stock-base status: %d %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			Loaded   bool   `json:"loaded"`
			FileName string `json:"fileName"`
			SavedAt  string `json:"savedAt"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode stock-base status: %v", err)
		}
		return payload.Loaded, payload.FileName, payload.SavedAt
	}
	if loaded, fileName, savedAt := getStatus(handler); !loaded || fileName != "Экспорт тд комплект.xlsx" || savedAt != "" {
		t.Fatalf("unexpected embedded base status: loaded=%t fileName=%q savedAt=%q", loaded, fileName, savedAt)
	}

	upload := postStockBaseUpload(t, handler, "База отдела.xlsx", makeStockBaseUploadWorkbook(t))
	if upload.Code != http.StatusOK {
		t.Fatalf("upload stock base: %d %s", upload.Code, upload.Body.String())
	}
	var uploadResult struct {
		SavedAt string `json:"savedAt"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResult); err != nil {
		t.Fatalf("decode stock-base upload response: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, uploadResult.SavedAt); err != nil {
		t.Fatalf("upload response has invalid savedAt %q: %v", uploadResult.SavedAt, err)
	}
	if loaded, fileName, savedAt := getStatus(handler); !loaded || fileName != "База отдела.xlsx" || savedAt != uploadResult.SavedAt {
		t.Fatalf("unexpected uploaded base status: loaded=%t fileName=%q savedAt=%q want %q", loaded, fileName, savedAt, uploadResult.SavedAt)
	}

	restarted := New(false)
	restarted.SetSaveDir(saveDir)
	if loaded, fileName, savedAt := getStatus(restarted.Handler()); !loaded || fileName != "База отдела.xlsx" || savedAt != uploadResult.SavedAt {
		t.Fatalf("uploaded base status was not restored: loaded=%t fileName=%q savedAt=%q want %q", loaded, fileName, savedAt, uploadResult.SavedAt)
	}
}

func makeStockBaseUploadWorkbook(t *testing.T) []byte {
	t.Helper()
	const sheet = `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
		`<row r="1">` +
		`<c r="A1" t="inlineStr"><is><t>name</t></is></c>` +
		`<c r="B1" t="inlineStr"><is><t>vendor_code</t></is></c>` +
		`<c r="C1" t="inlineStr"><is><t>price_wholesale</t></is></c>` +
		`<c r="D1" t="inlineStr"><is><t>warehouse_all</t></is></c>` +
		`<c r="E1" t="inlineStr"><is><t>Последний поставщик</t></is></c>` +
		`</row>` +
		`<row r="2">` +
		`<c r="A2" t="inlineStr"><is><t>Ключ ТД Комплект</t></is></c>` +
		`<c r="B2" t="inlineStr"><is><t>TDK-1</t></is></c>` +
		`<c r="C2"><v>11.25</v></c><c r="D2"><v>8</v></c>` +
		`<c r="E2" t="inlineStr"><is><t>ООО &quot;ТД Комплект&quot;</t></is></c>` +
		`</row>` +
		`<row r="3">` +
		`<c r="A3" t="inlineStr"><is><t>Чужой артикул</t></is></c>` +
		`<c r="B3" t="inlineStr"><is><t>OTHER-1</t></is></c>` +
		`<c r="C3"><v>99</v></c><c r="D3"><v>9</v></c>` +
		`<c r="E3" t="inlineStr"><is><t>ООО Другой поставщик</t></is></c>` +
		`</row>` +
		`</sheetData></worksheet>`
	var raw bytes.Buffer
	writer := zip.NewWriter(&raw)
	file, err := writer.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(sheet)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func postStockBaseUpload(t *testing.T, handler http.Handler, fileName string, raw []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/stock-base/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestStockBaseUploadFiltersSupplierPersistsAndDrivesReplace(t *testing.T) {
	saveDir := t.TempDir()
	app := New(false)
	app.SetSaveDir(saveDir)
	handler := app.Handler()
	raw := makeStockBaseUploadWorkbook(t)

	upload := postStockBaseUpload(t, handler, `C:\imports\База ТД Комплект.xlsx`, raw)
	if upload.Code != http.StatusOK {
		t.Fatalf("upload stock base: %d %s", upload.Code, upload.Body.String())
	}
	var uploadResult struct {
		FileName string `json:"fileName"`
		Items    int    `json:"items"`
		SavedAt  string `json:"savedAt"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploadResult); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if uploadResult.FileName != "База ТД Комплект.xlsx" || uploadResult.Items != 1 {
		t.Fatalf("unexpected upload response: %+v", uploadResult)
	}
	if _, err := time.Parse(time.RFC3339, uploadResult.SavedAt); err != nil {
		t.Fatalf("upload response has invalid savedAt %q: %v", uploadResult.SavedAt, err)
	}

	getCatalog := func(h http.Handler) struct {
		FileName string               `json:"fileName"`
		SavedAt  string               `json:"savedAt"`
		Items    []xlsx.StockBaseItem `json:"items"`
	} {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stock-base/catalog", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET stock-base catalog: %d %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			FileName string               `json:"fileName"`
			SavedAt  string               `json:"savedAt"`
			Items    []xlsx.StockBaseItem `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode stock-base catalog: %v", err)
		}
		return payload
	}
	catalog := getCatalog(handler)
	if catalog.FileName != uploadResult.FileName || catalog.SavedAt != uploadResult.SavedAt || len(catalog.Items) != 1 || catalog.Items[0].ID != 2 || catalog.Items[0].VendorCode != "TDK-1" {
		t.Fatalf("uploaded base was not filtered to ТД Комплект or lost its save date: %+v", catalog)
	}

	// A rejected upload must not replace the valid saved catalog.
	badUpload := postStockBaseUpload(t, handler, "bad.xlsx", []byte("not an XLSX"))
	if badUpload.Code != http.StatusBadRequest {
		t.Fatalf("invalid upload should be rejected, got %d: %s", badUpload.Code, badUpload.Body.String())
	}
	if got := getCatalog(handler); got.FileName != uploadResult.FileName || len(got.Items) != 1 {
		t.Fatalf("invalid upload changed the active catalog: %+v", got)
	}

	workbookPath := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	if err := app.LoadWorkbookFromPath(workbookPath); err != nil {
		t.Fatalf("load statement workbook: %v", err)
	}
	var target model.RawItem
	for _, item := range app.wb.Items {
		if xlsx.IsTDKomplektSupplier(item.Supplier) {
			target = item
			break
		}
	}
	if target.ExcelRow == 0 {
		t.Fatal("statement fixture has no ТД Комплект supplier row")
	}
	body, _ := json.Marshal(stockBaseReplaceRequest{ExcelRow: target.ExcelRow, CatalogID: 2})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/stock-base/replace", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("replace from uploaded catalog: %d %s", rec.Code, rec.Body.String())
	}
	replacementIndex := findWorkbookItemIndex(app.wb, target.ExcelRow)
	if replacementIndex < 0 {
		t.Fatalf("replacement row %d disappeared from the workbook", target.ExcelRow)
	}
	replacement := app.wb.Items[replacementIndex]
	if replacement.SKU != "TDK-1" || replacement.Name != "Ключ ТД Комплект" || replacement.PurchasePrice != 11.25 {
		t.Fatalf("replacement did not use the uploaded catalog: %+v", replacement)
	}

	restarted := New(false)
	restarted.SetSaveDir(saveDir)
	persisted := getCatalog(restarted.Handler())
	if persisted.FileName != uploadResult.FileName || len(persisted.Items) != 1 || persisted.Items[0].VendorCode != "TDK-1" {
		t.Fatalf("uploaded base was not restored after restart: %+v", persisted)
	}
}
