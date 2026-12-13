package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slchumak75-sketch/Ostatki-2/internal/model"
	"github.com/slchumak75-sketch/Ostatki-2/internal/server"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

// Батч-36: «Загрузить заказ» — файл заказа (с переименованными складами
// «Мирсититорг»/«Мирстроймаркет» и пустыми артикулами) сопоставляется с
// ведомостью и перезаписывает значения столбца «Заказ».
func TestImportOrderEndpoint(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "Ведомость с периодом ОК (1).xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	app := server.New(false)
	app.SetSaveDir(t.TempDir())
	if err := app.LoadWorkbookFromBytes(raw, "veedomost-test.xlsx"); err != nil {
		t.Fatal(err)
	}

	// Собираем заказ из первой строки с поставщиком: склад — внутреннее имя
	// (генератор сам выведет название организации), артикул пуст, количество 25.
	base, err := firstWorkbookItem(app)
	if err != nil {
		t.Fatal(err)
	}
	if base.Supplier == "" {
		t.Fatal("test fixture needs a row with an original supplier")
	}
	supplierFromFilename := "Тестовый поставщик из имени файла"
	if supplierFromFilename == base.Supplier {
		supplierFromFilename += " 2"
	}
	filename := xlsx.FormatSupplierOrderFilename(base.Warehouse, supplierFromFilename, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	rep := &model.CalculationReport{Items: []model.CalculatedItem{
		{RawItem: model.RawItem{Warehouse: base.Warehouse, SKU: " ", Name: base.Name, Supplier: base.Supplier, ClosingStock: 1}, SumSalesLast12M: 3, FinalOrderQty: 25},
	}}
	orderBytes, err := xlsx.GenerateSingleSupplierOrderXLSX(rep, "", base.Supplier)
	if err != nil {
		t.Fatal(err)
	}

	rec := importOrder(t, app, filename, orderBytes)
	if rec.Code != http.StatusOK {
		t.Fatalf("import order: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		ImportSummary *struct {
			Applied          int      `json:"applied"`
			Cleared          int      `json:"cleared"`
			Unmatched        []string `json:"unmatched"`
			Total            int      `json:"total"`
			SupplierFromFile string   `json:"supplierFromFile"`
			SupplierRows     int      `json:"supplierRows"`
			SupplierChanged  int      `json:"supplierChanged"`
		} `json:"importSummary"`
		SupplierOriginals map[int]string `json:"supplierOriginals"`
		Report            *struct {
			Items []struct {
				ExcelRow      int    `json:"excelRow"`
				SKU           string `json:"sku"`
				Name          string `json:"name"`
				Supplier      string `json:"supplier"`
				FinalOrderQty int    `json:"finalOrderQty"`
			} `json:"items"`
		} `json:"report"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.ImportSummary == nil || env.ImportSummary.Applied != 1 {
		t.Fatalf("expected applied=1, got %+v", env.ImportSummary)
	}
	if len(env.ImportSummary.Unmatched) != 0 {
		t.Fatalf("unexpected unmatched: %v", env.ImportSummary.Unmatched)
	}
	expectedSupplier := xlsx.CleanFilenamePart(supplierFromFilename)
	if env.ImportSummary.SupplierFromFile != expectedSupplier || env.ImportSummary.SupplierRows != 1 || env.ImportSummary.SupplierChanged != 1 {
		t.Fatalf("supplier import summary = %+v, want supplier %q applied/changed to one row", env.ImportSummary, expectedSupplier)
	}
	if env.SupplierOriginals[base.ExcelRow] != base.Supplier {
		t.Fatalf("supplier original = %q, want %q", env.SupplierOriginals[base.ExcelRow], base.Supplier)
	}
	found := false
	for _, it := range env.Report.Items {
		if it.Name == base.Name && it.FinalOrderQty == 25 && it.Supplier == expectedSupplier {
			found = true
		}
	}
	if !found {
		t.Fatalf("order quantity and supplier from the filename were not applied to the matched item")
	}

	// Arbitrary names must preserve the supplier set by the previous import,
	// while still importing the order quantities.
	rec = importOrder(t, app, "заказ.xlsx", orderBytes)
	if rec.Code != http.StatusOK {
		t.Fatalf("import order with unrecognized filename: %d %s", rec.Code, rec.Body.String())
	}
	env.ImportSummary = nil
	env.SupplierOriginals = nil
	env.Report = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.ImportSummary == nil || env.ImportSummary.Applied != 1 || env.ImportSummary.SupplierFromFile != "" || env.ImportSummary.SupplierRows != 0 || env.ImportSummary.SupplierChanged != 0 {
		t.Fatalf("unrecognized filename should only import quantities, got summary %+v", env.ImportSummary)
	}
	if env.SupplierOriginals[base.ExcelRow] != base.Supplier {
		t.Fatalf("unrecognized filename changed supplier tracking: got %q, want %q", env.SupplierOriginals[base.ExcelRow], base.Supplier)
	}
	for _, it := range env.Report.Items {
		if it.ExcelRow == base.ExcelRow {
			if it.FinalOrderQty != 25 || it.Supplier != expectedSupplier {
				t.Fatalf("unrecognized filename changed imported row: qty=%d supplier=%q", it.FinalOrderQty, it.Supplier)
			}
			return
		}
	}
	t.Fatal("matched row missing after import with unrecognized filename")
}

func importOrder(t *testing.T, app *server.AppServer, filename string, orderBytes []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fw.Write(orderBytes); err != nil {
		t.Fatal(err)
	}
	if err = mw.Close(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/import/order", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	app.Handler().ServeHTTP(rec, req)
	return rec
}

func firstWorkbookItem(app *server.AppServer) (model.RawItem, error) {
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	data, err := io.ReadAll(rec.Body)
	if err != nil {
		return model.RawItem{}, err
	}
	var env struct {
		Report *struct {
			Items []struct {
				ExcelRow  int    `json:"excelRow"`
				Warehouse string `json:"warehouse"`
				SKU       string `json:"sku"`
				Name      string `json:"name"`
				Supplier  string `json:"supplier"`
			} `json:"items"`
		} `json:"report"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return model.RawItem{}, err
	}
	if env.Report == nil || len(env.Report.Items) == 0 {
		return model.RawItem{}, os.ErrNotExist
	}
	for _, it := range env.Report.Items {
		if strings.TrimSpace(it.Supplier) != "" {
			return model.RawItem{Warehouse: it.Warehouse, SKU: it.SKU, Name: it.Name, Supplier: it.Supplier, ExcelRow: it.ExcelRow}, nil
		}
	}
	return model.RawItem{}, os.ErrNotExist
}
