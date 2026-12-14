package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/slchumak75-sketch/Ostatki-2/internal/forecast"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

// Подмена поставщика в отдельной строке: значение пишется в книгу,
// исходный поставщик отслеживается и возвращается отменой по истории.
func TestSupplierOverrideRowSubstitutionAndHistory(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := New(false)
	repoFile := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	if err := app.LoadWorkbookFromPath(repoFile); err != nil {
		t.Fatal(err)
	}
	h := app.Handler()

	row, original := 0, ""
	for _, it := range app.report.Items {
		if it.Supplier != "" {
			row, original = it.ExcelRow, it.Supplier
			break
		}
	}
	if row == 0 {
		t.Fatal("fixture needs a row with a supplier")
	}

	// Снимок истории ДО подмены.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/action-history", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("history GET: %d %s", rec.Code, rec.Body.String())
	}
	var before actionHistorySnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}

	// Подмена поставщика в одной строке.
	body, _ := json.Marshal(map[string]any{"excelRow": row, "supplier": "Подменный поставщик"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("supplier-override: %d %s", rec.Code, rec.Body.String())
	}
	var env stateEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Report == nil {
		t.Fatal("envelope must include the report")
	}
	for _, it := range env.Report.Items {
		if it.ExcelRow == row && it.Supplier != "Подменный поставщик" {
			t.Fatalf("report row %d supplier = %q, want substituted", row, it.Supplier)
		}
		if it.ExcelRow != row && it.Supplier == "Подменный поставщик" {
			t.Fatalf("row %d must keep its own supplier", it.ExcelRow)
		}
	}
	for i := range app.wb.Items {
		if app.wb.Items[i].ExcelRow == row && app.wb.Items[i].Supplier != "Подменный поставщик" {
			t.Fatalf("workbook row %d supplier = %q, want substituted", row, app.wb.Items[i].Supplier)
		}
	}
	if app.supplierOriginals[row] != original {
		t.Fatalf("original supplier not tracked: got %q, want %q", app.supplierOriginals[row], original)
	}
	if env.SupplierOriginals[row] != original {
		t.Fatalf("envelope must expose originals: got %q", env.SupplierOriginals[row])
	}

	// Снимок ПОСЛЕ подмены содержит подмену с исходным поставщиком.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/action-history", nil))
	var after actionHistorySnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	sub, ok := after.SupplierSubs[row]
	if !ok || sub.Original != original || sub.Current != "Подменный поставщик" {
		t.Fatalf("snapshot must contain the substitution, got %+v (ok=%v)", sub, ok)
	}

	// Отмена по снимку «до»: поставщик строки возвращается, подмена забыта.
	restored, _ := json.Marshal(before)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/action-history", bytes.NewReader(restored)))
	if rec.Code != http.StatusOK {
		t.Fatalf("history restore: %d %s", rec.Code, rec.Body.String())
	}
	for i := range app.wb.Items {
		if app.wb.Items[i].ExcelRow == row && app.wb.Items[i].Supplier != original {
			t.Fatalf("history restore: row %d supplier = %q, want %q", row, app.wb.Items[i].Supplier, original)
		}
	}
	if _, tracked := app.supplierOriginals[row]; tracked {
		t.Fatal("history restore must forget the substitution")
	}

	// Повторная подмена и возврат пустым значением supplier.
	body, _ = json.Marshal(map[string]any{"excelRow": row, "supplier": "Подменный поставщик"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("second substitution: %d %s", rec.Code, rec.Body.String())
	}
	body, _ = json.Marshal(map[string]any{"excelRow": row, "supplier": ""})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("revert with empty supplier: %d %s", rec.Code, rec.Body.String())
	}
	for i := range app.wb.Items {
		if app.wb.Items[i].ExcelRow == row && app.wb.Items[i].Supplier != original {
			t.Fatalf("empty supplier must restore original: row %d = %q, want %q", row, app.wb.Items[i].Supplier, original)
		}
	}
	if _, tracked := app.supplierOriginals[row]; tracked {
		t.Fatal("revert must forget the substitution")
	}

	// Неверная строка отклоняется.
	body, _ = json.Marshal(map[string]any{"excelRow": 999999, "supplier": "X"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid row must be 400, got %d", rec.Code)
	}
}

func TestSupplierOverridePersistsAcrossSavedDatabaseReload(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saveDir := t.TempDir()
	app := New(false)
	app.SetSaveDir(saveDir)
	repoFile := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	if err := app.LoadWorkbookFromPath(repoFile); err != nil {
		t.Fatal(err)
	}

	row, original := 0, ""
	for _, item := range app.wb.Items {
		if item.Supplier != "" {
			row, original = item.ExcelRow, item.Supplier
			break
		}
	}
	if row == 0 {
		t.Fatal("fixture needs a row with a supplier")
	}
	app.mu.Lock()
	app.overrides[row] = 7
	app.report = forecast.CalculateExplicit(app.wb, app.params, app.overrides, app.orderExclusionsLocked(app.wb))
	app.mu.Unlock()

	const replacement = "Подменный поставщик"
	body, _ := json.Marshal(map[string]any{"excelRow": row, "supplier": replacement})
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("supplier-override: %d %s", rec.Code, rec.Body.String())
	}

	// Закрытие должно само сохранить ведомость с изменением поставщика.
	app.Shutdown()
	app.mu.RLock()
	savedPath, savedName := app.savedDBPath, app.savedDBName
	app.mu.RUnlock()
	if savedPath == "" || savedName == "" {
		t.Fatal("shutdown did not create a saved database")
	}
	saved, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("read saved database: %v", err)
	}
	snapshot, err := xlsx.ExtractSavedDatabaseSnapshot(saved)
	if err != nil || snapshot == nil {
		t.Fatalf("extract saved state: snapshot=%v err=%v", snapshot, err)
	}
	if sub, ok := snapshot.SupplierSubstitutions[row]; !ok || sub.Original != original || sub.Current != replacement {
		t.Fatalf("saved supplier substitution = %+v (ok=%v), want original %q and current %q", sub, ok, original, replacement)
	}

	assertRestored := func(restored *AppServer, label string) {
		t.Helper()
		idx := findWorkbookItemIndex(restored.wb, row)
		if idx < 0 || restored.wb.Items[idx].Supplier != replacement {
			t.Fatalf("%s lost supplier replacement: row=%d index=%d", label, row, idx)
		}
		if got := restored.supplierOriginals[row]; got != original {
			t.Fatalf("%s original supplier = %q, want %q", label, got, original)
		}
		if restored.overrides[row] != 7 {
			t.Fatalf("%s lost order quantity: got %d, want 7", label, restored.overrides[row])
		}
		for _, item := range restored.report.Items {
			if item.ExcelRow == row {
				if item.Supplier != replacement || item.FinalOrderQty != 7 {
					t.Fatalf("%s report row = supplier %q, qty %d; want %q, 7", label, item.Supplier, item.FinalOrderQty, replacement)
				}
				return
			}
		}
		t.Fatalf("%s report does not contain row %d", label, row)
	}

	// Проверяем путь кнопки «Загрузить сохранённую ведомость».
	restored := New(false)
	if err := restored.restoreSavedDatabaseBytes(saved, savedName, savedPath); err != nil {
		t.Fatalf("restore saved database: %v", err)
	}
	assertRestored(restored, "saved-database restore")

	// Проверяем точный endpoint списка «Загрузить сохранённую ведомость».
	fromSavedList := New(false)
	fromSavedList.SetSaveDir(saveDir)
	loadBody, _ := json.Marshal(map[string]string{"fileName": savedName})
	rec = httptest.NewRecorder()
	fromSavedList.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/db/load", bytes.NewReader(loadBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("api/db/load: %d %s", rec.Code, rec.Body.String())
	}
	assertRestored(fromSavedList, "saved-list load")

	// Также обычный выбор файла / перетаскивание должно распознавать встроенный снимок.
	uploaded := New(false)
	if err := uploaded.LoadWorkbookFromBytes(saved, savedName); err != nil {
		t.Fatalf("load saved database through ordinary file upload: %v", err)
	}
	assertRestored(uploaded, "ordinary file upload")
}

func TestSupplierOverridePersistsWhenSavingOriginalWorkbookInPlace(t *testing.T) {
	repoFile := filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx")
	raw, err := os.ReadFile(repoFile)
	if err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(t.TempDir(), "Исходная ведомость.xlsx")
	if err := os.WriteFile(sourcePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	app := New(false)
	if err := app.LoadWorkbookFromPath(sourcePath); err != nil {
		t.Fatal(err)
	}
	row, original := 0, ""
	for _, item := range app.wb.Items {
		if item.Supplier != "" {
			row, original = item.ExcelRow, item.Supplier
			break
		}
	}
	if row == 0 {
		t.Fatal("fixture needs a row with a supplier")
	}
	app.mu.Lock()
	app.overrides[row] = 7
	app.report = forecast.CalculateExplicit(app.wb, app.params, app.overrides, app.orderExclusionsLocked(app.wb))
	app.mu.Unlock()

	const replacement = "Поставщик для сохранения в исходный файл"
	body, _ := json.Marshal(map[string]any{"excelRow": row, "supplier": replacement})
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("supplier-override: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/save-inplace", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("save-inplace: %d %s", rec.Code, rec.Body.String())
	}
	saved, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := xlsx.ExtractSavedDatabaseSnapshot(saved)
	if err != nil || snapshot == nil {
		t.Fatalf("in-place save omitted saved-state snapshot: snapshot=%v err=%v", snapshot, err)
	}
	if sub, ok := snapshot.SupplierSubstitutions[row]; !ok || sub.Original != original || sub.Current != replacement {
		t.Fatalf("in-place supplier substitution = %+v (ok=%v), want original %q and current %q", sub, ok, original, replacement)
	}

	reopened := New(false)
	if err := reopened.LoadWorkbookFromPath(sourcePath); err != nil {
		t.Fatalf("reload in-place workbook: %v", err)
	}
	idx := findWorkbookItemIndex(reopened.wb, row)
	if idx < 0 {
		t.Fatalf("in-place reload lost row %d", row)
	}
	if reopened.wb.Items[idx].Supplier != replacement || reopened.supplierOriginals[row] != original {
		t.Fatalf("in-place reload lost supplier replacement: item=%+v original=%q", reopened.wb.Items[idx], reopened.supplierOriginals[row])
	}
	if reopened.overrides[row] != 7 {
		t.Fatalf("in-place reload lost order quantity: got %d, want 7", reopened.overrides[row])
	}

	// Saving again after undo must remove the old substitution from the embedded snapshot.
	undoBody, _ := json.Marshal(map[string]any{"excelRow": row, "supplier": ""})
	rec = httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supplier-override", bytes.NewReader(undoBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("undo supplier-override: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/save-inplace", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("save-inplace after undo: %d %s", rec.Code, rec.Body.String())
	}
	saved, err = os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = xlsx.ExtractSavedDatabaseSnapshot(saved)
	if err != nil || snapshot == nil || len(snapshot.SupplierSubstitutions) != 0 {
		t.Fatalf("second in-place save retained stale supplier substitutions: snapshot=%+v err=%v", snapshot, err)
	}
	finalReload := New(false)
	if err := finalReload.LoadWorkbookFromPath(sourcePath); err != nil {
		t.Fatalf("reload after undo: %v", err)
	}
	finalIndex := findWorkbookItemIndex(finalReload.wb, row)
	if finalIndex < 0 || finalReload.wb.Items[finalIndex].Supplier != original || len(finalReload.supplierOriginals) != 0 {
		t.Fatalf("reload after undo restored stale supplier: index=%d originals=%+v", finalIndex, finalReload.supplierOriginals)
	}
}
