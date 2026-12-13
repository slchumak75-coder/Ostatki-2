package xlsx

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"testing"
)

func makeStockBaseSupplierWorkbook(t *testing.T, barcodeHeader ...string) []byte {
	t.Helper()
	header := "barcode"
	if len(barcodeHeader) > 0 {
		header = barcodeHeader[0]
	}
	rows := [][]string{
		{"name", "vendor_code", header, "price_wholesale", "warehouse_all", "Последний\nпоставщик"},
		{"Товар ТД Комплект 1", "TD-1", "0460001234567", "12,50", "5", `ООО "ТД Комплект"`},
		{"Чужой товар", "OTHER-1", "0460007654321", "99", "10", `ООО "Другой поставщик"`},
		{"Товар ТД Комплект 2", "TD-2", "", "8", "0", `ТД Комплект`},
	}
	var sheet strings.Builder
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for rowIndex, values := range rows {
		rowNumber := rowIndex + 1
		sheet.WriteString(`<row r="` + strconv.Itoa(rowNumber) + `">`)
		for colIndex, value := range values {
			if value == "" {
				continue
			}
			cell := ColIndexToLetters(colIndex+1) + strconv.Itoa(rowNumber)
			sheet.WriteString(inlineStrCell(cell, 0, value))
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	file, err := writer.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(sheet.String())); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestParseStockBaseFiltersToTDKomplektWhenSupplierColumnExists(t *testing.T) {
	items, err := ParseStockBaseBytes(makeStockBaseSupplierWorkbook(t))
	if err != nil {
		t.Fatalf("ParseStockBaseBytes: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected two ТД Комплект rows, got %d: %+v", len(items), items)
	}
	if items[0].ID != 2 || items[0].Name != "Товар ТД Комплект 1" || items[0].Barcode != "0460001234567" || !items[0].Available {
		t.Fatalf("unexpected first supplier row or barcode: %+v", items[0])
	}
	if items[1].ID != 4 || items[1].Name != "Товар ТД Комплект 2" || items[1].Barcode != "" || items[1].Available {
		t.Fatalf("unexpected second supplier row or barcode: %+v", items[1])
	}
}

func TestParseStockBaseRecognizesKodAsBarcodeHeader(t *testing.T) {
	items, err := ParseStockBaseBytes(makeStockBaseSupplierWorkbook(t, "Код"))
	if err != nil {
		t.Fatalf("ParseStockBaseBytes with a «Код» barcode header: %v", err)
	}
	if len(items) == 0 || items[0].Barcode != "0460001234567" {
		t.Fatalf("barcode under «Код» header = %+v", items)
	}
}
