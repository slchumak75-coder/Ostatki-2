package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// StockBaseItem — одна позиция из «Экспорт тд комплект.xlsx».
type StockBaseItem struct {
	ID             int     `json:"id"` // номер строки в исходном Excel-файле
	Name           string  `json:"name"`
	VendorCode     string  `json:"vendorCode"`
	PriceWholesale float64 `json:"priceWholesale"`
	WarehouseAll   string  `json:"warehouseAll"`
	Available      bool    `json:"available"`
}

// ParseStockBaseBytes читает справочник по заголовкам name, vendor_code,
// price_wholesale и warehouse_all, не завися от порядка столбцов.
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
	nameCol, vendorCodeCol, priceCol, warehouseAllCol := 0, 0, 0, 0
	for i, row := range rows {
		for col, value := range row.cells {
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "name":
				nameCol = col
			case "vendor_code":
				vendorCodeCol = col
			case "price_wholesale":
				priceCol = col
			case "warehouse_all":
				warehouseAllCol = col
			}
		}
		if nameCol > 0 && vendorCodeCol > 0 && priceCol > 0 && warehouseAllCol > 0 {
			headerRow = i
			break
		}
		nameCol, vendorCodeCol, priceCol, warehouseAllCol = 0, 0, 0, 0
	}
	if headerRow < 0 {
		return nil, fmt.Errorf("в базе не найдены столбцы name, vendor_code, price_wholesale, warehouse_all")
	}

	items := make([]StockBaseItem, 0, len(rows)-headerRow-1)
	for _, row := range rows[headerRow+1:] {
		name := strings.TrimSpace(row.cellAt(nameCol))
		vendorCode := strings.TrimSpace(row.cellAt(vendorCodeCol))
		warehouseAll := strings.TrimSpace(row.cellAt(warehouseAllCol))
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
			PriceWholesale: price,
			WarehouseAll:   warehouseAll,
			Available:      stockBaseHasStock(warehouseAll),
		})
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("в базе товаров нет строк с наименованием или артикулом")
	}
	return items, nil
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
