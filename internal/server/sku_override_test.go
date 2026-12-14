package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

func TestSKUBarcodeOverrideUpdatesWorkbookHistoryAndSavedDatabase(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := New(false)
	app.SetSaveDir(t.TempDir())
	workbookPath := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	workbook, raw, err := xlsx.ReadFile(workbookPath)
	if err != nil {
		t.Fatalf("read statement workbook: %v", err)
	}
	if workbook.SKUCol <= 0 {
		t.Fatalf("fixture has no article column: SKUCol=%d", workbook.SKUCol)
	}
	var targetRow int
	for _, item := range workbook.Items {
		if item.SKU != "" {
			targetRow = item.ExcelRow
			break
		}
	}
	if targetRow == 0 {
		t.Fatal("statement fixture has no row with an article")
	}
	if workbook.BarcodeCol <= 0 {
		const barcodeCol = 49 // First free column after this fixture's 37 monthly columns.
		raw, err = xlsx.WriteCellOverridesLossless(raw, map[int]map[int]string{
			barcodeCol: {workbook.HeaderRow: "Код", targetRow: "0000000000001"},
		}, nil)
		if err != nil {
			t.Fatalf("add barcode fixture cells: %v", err)
		}
		workbook, err = xlsx.ParseBytes(raw, filepath.Base(workbookPath))
		if err != nil {
			t.Fatalf("parse barcode fixture: %v", err)
		}
	}
	idx := findWorkbookItemIndex(workbook, targetRow)
	if idx < 0 {
		t.Fatalf("fixture row %d disappeared after adding barcode column", targetRow)
	}
	original := skuBarcodePair{SKU: workbook.Items[idx].SKU, Barcode: workbook.Items[idx].Barcode}
	if workbook.BarcodeCol <= 0 {
		t.Fatal("barcode column was not recognized in the fixture")
	}
	if err := app.LoadWorkbookFromBytes(raw, filepath.Base(workbookPath)); err != nil {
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
	assertPair := func(want skuBarcodePair) {
		t.Helper()
		idx := findWorkbookItemIndex(app.wb, targetRow)
		if idx < 0 {
			t.Fatalf("Excel row %d not found in active workbook", targetRow)
		}
		item := app.wb.Items[idx]
		if item.SKU != want.SKU || item.Barcode != want.Barcode {
			t.Fatalf("active workbook pair=(%q, %q), want (%q, %q)", item.SKU, item.Barcode, want.SKU, want.Barcode)
		}
		for _, reportItem := range app.report.Items {
			if reportItem.ExcelRow == targetRow {
				if reportItem.SKU != want.SKU || reportItem.Barcode != want.Barcode {
					t.Fatalf("active report pair=(%q, %q), want (%q, %q)", reportItem.SKU, reportItem.Barcode, want.SKU, want.Barcode)
				}
				return
			}
		}
		t.Fatalf("Excel row %d not found in active report", targetRow)
	}

	before := getHistory()
	want := skuBarcodePair{SKU: "000042-TEST", Barcode: "0000123400567"}
	body, err := json.Marshal(skuBarcodeOverrideRequest{
		WorkbookID: app.historyWorkbookID.Load(),
		ExcelRow:   targetRow,
		SKU:        want.SKU,
		Barcode:    want.Barcode,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sku-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST sku-override: %d %s", rec.Code, rec.Body.String())
	}
	assertPair(want)
	if got := app.skuBarcodeOverrides[targetRow]; got != want {
		t.Fatalf("tracked override=%+v, want %+v", got, want)
	}
	if got := app.skuBarcodeOriginals[targetRow]; got != original {
		t.Fatalf("tracked original=%+v, want %+v", got, original)
	}
	parsed, err := xlsx.ParseBytes(app.rawXLSX, "edited.xlsx")
	if err != nil {
		t.Fatalf("edited XLSX does not parse: %v", err)
	}
	idx := findWorkbookItemIndex(parsed, targetRow)
	if idx < 0 {
		t.Fatalf("XLSX row %d disappeared after edit", targetRow)
	}
	if parsed.Items[idx].SKU != want.SKU || parsed.Items[idx].Barcode != want.Barcode {
		t.Fatalf("XLSX lost the text pair: row=%d item=%+v", targetRow, parsed.Items[idx])
	}
	after := getHistory()
	if got := after.SKUBarcodeOverrides[targetRow]; got != want {
		t.Fatalf("action history override=%+v, want %+v", got, want)
	}

	applyHistory(before)
	assertPair(original)
	parsed, err = xlsx.ParseBytes(app.rawXLSX, "undo.xlsx")
	if err != nil {
		t.Fatalf("undone XLSX does not parse: %v", err)
	}
	idx = findWorkbookItemIndex(parsed, targetRow)
	if idx < 0 {
		t.Fatalf("XLSX row %d disappeared after undo", targetRow)
	}
	if parsed.Items[idx].SKU != original.SKU || parsed.Items[idx].Barcode != original.Barcode {
		t.Fatalf("undo did not restore the source cells: row=%d item=%+v", targetRow, parsed.Items[idx])
	}
	applyHistory(after)
	assertPair(want)

	app.mu.Lock()
	saved, err := app.saveDatabaseCoreLocked()
	app.mu.Unlock()
	if err != nil {
		t.Fatalf("save edited statement: %v", err)
	}
	savedRaw, err := os.ReadFile(saved.FilePath)
	if err != nil {
		t.Fatalf("read saved statement: %v", err)
	}
	restored := New(false)
	restored.SetSaveDir(t.TempDir())
	if err := restored.restoreSavedDatabaseBytes(savedRaw, saved.FileName, saved.FilePath); err != nil {
		t.Fatalf("restore saved statement: %v", err)
	}
	idx = findWorkbookItemIndex(restored.wb, targetRow)
	if idx < 0 {
		t.Fatalf("saved statement lost row %d", targetRow)
	}
	if restored.wb.Items[idx].SKU != want.SKU || restored.wb.Items[idx].Barcode != want.Barcode {
		t.Fatalf("saved statement lost the copied pair: row=%d item=%+v", targetRow, restored.wb.Items[idx])
	}
}
