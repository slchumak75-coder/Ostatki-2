package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// StockBaseItem — одна позиция из «Экспорт тд комплект.xlsx».
type StockBaseItem struct {
	ID             int     `json:"id"` // номер строки в исходном Excel-файле
	Name           string  `json:"name"`
	VendorCode     string  `json:"vendorCode"`
	Barcode        string  `json:"barcode"`
	PriceWholesale float64 `json:"priceWholesale"`
	WarehouseAll   string  `json:"warehouseAll"`
	Available      bool    `json:"available"`
}

// ParseStockBaseBytes читает справочник по заголовкам name, vendor_code,
// price_wholesale и warehouse_all, а также необязательному barcode, независимо
// от порядка столбцов. Если экспорт содержит столбец поставщика, в базу включается только номенклатура ТД Комплект;
// файлы без такого столбца считаются готовым экспортом одного поставщика.
func ParseStockBaseBytes(raw []byte) ([]StockBaseItem, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("пустой файл базы товаров")
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("некорректный XLSX базы товаров: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, file := range zr.File {
		files[file.Name] = file
	}
	_, sheetPath, err := resolveFirstSheet(files)
	if err != nil {
		return nil, err
	}
	if files[sheetPath] == nil {
		return nil, fmt.Errorf("не найден лист %s", sheetPath)
	}
	shared, err := readSharedStrings(files["xl/sharedStrings.xml"])
	if err != nil {
		return nil, err
	}
	rows, err := parseWorksheetRows(files[sheetPath], shared)
	if err != nil {
		return nil, fmt.Errorf("чтение листа базы товаров: %w", err)
	}

	headerRow := -1
	nameCol, vendorCodeCol, barcodeCol, priceCol, warehouseAllCol, supplierCol := 0, 0, 0, 0, 0, 0
	for i, row := range rows {
		for col, value := range row.cells {
			switch normalizeStockBaseHeader(value) {
			case "name":
				nameCol = col
			case "vendor_code":
				vendorCodeCol = col
			case "barcode", "bar_code", "bar code", "код", "код товара", "штрихкод", "штрих-код", "штрих код":
				barcodeCol = col
			case "price_wholesale":
				priceCol = col
			case "warehouse_all":
				warehouseAllCol = col
			case "supplier", "supplier name", "supplier_name", "last supplier", "last supplier name", "last_supplier", "last_supplier_name", "поставщик", "последний поставщик":
				supplierCol = col
			}
		}
		if nameCol > 0 && vendorCodeCol > 0 && priceCol > 0 && warehouseAllCol > 0 {
			headerRow = i
			break
		}
		nameCol, vendorCodeCol, barcodeCol, priceCol, warehouseAllCol, supplierCol = 0, 0, 0, 0, 0, 0
	}
	if headerRow < 0 {
		return nil, fmt.Errorf("в базе не найдены столбцы name, vendor_code, price_wholesale, warehouse_all")
	}

	items := make([]StockBaseItem, 0, len(rows)-headerRow-1)
	for _, row := range rows[headerRow+1:] {
		name := strings.TrimSpace(row.cellAt(nameCol))
		vendorCode := strings.TrimSpace(row.cellAt(vendorCodeCol))
		barcode := ""
		if barcodeCol > 0 {
			barcode = strings.TrimSpace(row.cellAt(barcodeCol))
		}
		warehouseAll := strings.TrimSpace(row.cellAt(warehouseAllCol))
		if supplierCol > 0 && !IsTDKomplektSupplier(row.cellAt(supplierCol)) {
			continue
		}
		if name == "" && vendorCode == "" {
			continue
		}
		price := ParseFlexibleFloat(row.cellAt(priceCol))
		if math.IsNaN(price) || math.IsInf(price, 0) {
			price = 0
		}
		items = append(items, StockBaseItem{
			ID:             row.num,
			Name:           name,
			VendorCode:     vendorCode,
			Barcode:        barcode,
			PriceWholesale: price,
			WarehouseAll:   warehouseAll,
			Available:      stockBaseHasStock(warehouseAll),
		})
	}
	if len(items) == 0 {
		if supplierCol > 0 {
			return nil, fmt.Errorf("в базе нет номенклатуры поставщика «ТД Комплект»")
		}
		return nil, fmt.Errorf("в базе товаров нет строк с наименованием или артикулом")
	}
	return items, nil
}

func normalizeStockBaseHeader(value string) string {
	value = strings.ReplaceAll(value, "\u00a0", " ")
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

// IsTDKomplektSupplier reports whether a supplier label identifies ТД Комплект.
// It is shared by catalog parsing and statement-row validation so both sides of
// the comparison use the same supplier rule.
func IsTDKomplektSupplier(value string) bool {
	var normalized strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "ё", "е")) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			normalized.WriteRune(r)
		}
	}
	return strings.Contains(normalized.String(), "тдкомплект")
}

func stockBaseHasStock(raw string) bool {
	value := strings.TrimSpace(strings.ReplaceAll(raw, "\u00a0", ""))
	if value == "" {
		return false
	}
	if numeric, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64); err == nil {
		return numeric != 0
	}
	// В warehouse_all также встречаются непустые подписи вроде «10 дней».
	// Извлекаем их числовую часть: «0 дней» — нет в наличии, любое ненулевое
	// значение — доступно для выбора.
	if numberTokenRe.MatchString(value) {
		return ParseFlexibleFloat(value) != 0
	}
	return !strings.EqualFold(value, "0")
}
