package server

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"

	"github.com/slchumak75-sketch/Ostatki-2/internal/forecast"
	"github.com/slchumak75-sketch/Ostatki-2/internal/model"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

// База лежит в репозитории и вшивается в программу: после сборки приложению
// не требуется доступ к GitHub или к исходной папке проекта.
//
//go:embed "data/Экспорт тд комплект.xlsx"
var embeddedStockBase embed.FS

var stockBaseCache struct {
	once  sync.Once
	items []xlsx.StockBaseItem
	err   error
}

type stockBaseSubstitution struct {
	OriginalSKU   string  `json:"originalSku"`
	CurrentSKU    string  `json:"currentSku"`
	OriginalPrice float64 `json:"originalPrice"`
	CurrentPrice  float64 `json:"currentPrice"`
}

type stockBaseReplaceRequest struct {
	ExcelRow  int `json:"excelRow"`
	CatalogID int `json:"catalogId"`
}

func loadStockBaseCatalog() ([]xlsx.StockBaseItem, error) {
	stockBaseCache.once.Do(func() {
		raw, err := embeddedStockBase.ReadFile("data/Экспорт тд комплект.xlsx")
		if err != nil {
			stockBaseCache.err = fmt.Errorf("не удалось прочитать встроенную базу товаров: %w", err)
			return
		}
		stockBaseCache.items, stockBaseCache.err = xlsx.ParseStockBaseBytes(raw)
	})
	return stockBaseCache.items, stockBaseCache.err
}

func (s *AppServer) handleStockBaseCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод GET")
		return
	}
	s.touchHeartbeat()
	items, err := loadStockBaseCatalog()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONForRequest(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *AppServer) handleStockBaseReplace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод POST")
		return
	}
	s.touchHeartbeat()
	var req stockBaseReplaceRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный запрос: "+err.Error())
		return
	}
	if req.ExcelRow <= 0 || req.CatalogID <= 0 {
		writeError(w, http.StatusBadRequest, "неверная строка ведомости или базы")
		return
	}
	catalog, err := loadStockBaseCatalog()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var selected *xlsx.StockBaseItem
	for i := range catalog {
		if catalog[i].ID == req.CatalogID {
			selected = &catalog[i]
			break
		}
	}
	if selected == nil || !selected.Available || strings.TrimSpace(selected.Name) == "" {
		writeError(w, http.StatusBadRequest, "выбранный товар отсутствует в базе или не в наличии")
		return
	}
	if math.IsNaN(selected.PriceWholesale) || math.IsInf(selected.PriceWholesale, 0) || selected.PriceWholesale < 0 {
		writeError(w, http.StatusBadRequest, "у выбранного товара некорректная оптовая цена")
		return
	}

	s.mu.Lock()
	if s.wb == nil || s.report == nil || len(s.rawXLSX) == 0 {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "сначала загрузите ведомость")
		return
	}
	idx := s.indexOfExcelRowLocked(req.ExcelRow)
	if idx < 0 {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "строка ведомости не найдена")
		return
	}
	nameCol := s.wb.NameCol
	if nameCol <= 0 {
		nameCol = 4
	}
	skuCol := s.wb.SKUCol
	if skuCol <= 0 {
		skuCol = 3
	}
	priceCol := s.wb.PurchasePriceCol
	if priceCol <= 0 {
		priceCol = 9
	}
	row := req.ExcelRow
	name := strings.TrimSpace(selected.Name)
	vendorCode := strings.TrimSpace(selected.VendorCode)
	if nameCol == skuCol || nameCol == priceCol || skuCol == priceCol {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "в ведомости не удалось определить отдельные колонки названия, артикула и цены")
		return
	}
	updated, err := xlsx.WriteCellOverridesLossless(s.rawXLSX,
		map[int]map[int]string{
			nameCol: {row: name},
			skuCol:  {row: vendorCode},
		},
		map[int]map[int]float64{priceCol: {row: selected.PriceWholesale}},
	)
	if err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "не удалось обновить строку в XLSX: "+err.Error())
		return
	}

	// Пересчитываем и собираем новую книгу отдельно, не меняя объект, который
	// могут читать фоновые расчёты других запросов. Commit выполняется только
	// если исходные данные не изменились за время пересчёта.
	currentWorkbook := s.wb
	rawSnapshot := append([]byte(nil), s.rawXLSX...)
	workbookSnapshot := *currentWorkbook
	workbookSnapshot.Items = append([]model.RawItem(nil), currentWorkbook.Items...)
	item := &workbookSnapshot.Items[idx]
	nameOriginals := s.nameOriginalsCopyLocked()
	nameOverrides := s.nameOverridesCopyLocked()
	if item.Name != name {
		if _, tracked := nameOriginals[row]; !tracked {
			nameOriginals[row] = item.Name
		}
	}
	if original, tracked := nameOriginals[row]; tracked {
		if name == original {
			delete(nameOverrides, row)
		} else {
			nameOverrides[row] = name
		}
	}
	stockBaseSubstitutions := s.stockBaseSubstitutionsCopyLocked()
	sub, tracked := stockBaseSubstitutions[row]
	if !tracked {
		sub.OriginalSKU = item.SKU
		sub.OriginalPrice = item.PurchasePrice
	}
	sub.CurrentSKU = vendorCode
	sub.CurrentPrice = selected.PriceWholesale
	if sub.CurrentSKU == sub.OriginalSKU && sub.CurrentPrice == sub.OriginalPrice {
		delete(stockBaseSubstitutions, row)
	} else {
		stockBaseSubstitutions[row] = sub
	}
	item.Name = name
	item.SKU = vendorCode
	item.PurchasePrice = selected.PriceWholesale

	overrides := make(map[int]int, len(s.overrides))
	for excelRow, quantity := range s.overrides {
		overrides[excelRow] = quantity
	}
	params := s.params
	existingExclusions := s.orderExclusionsLocked(currentWorkbook)
	excludedRows := s.orderExclusionsLocked(&workbookSnapshot)
	epoch := s.epoch.Load()
	s.mu.Unlock()

	report := forecast.CalculateExplicit(&workbookSnapshot, params, overrides, excludedRows)

	s.mu.Lock()
	if s.wb != currentWorkbook || s.epoch.Load() != epoch || s.params != params || !stockBaseIntMapsEqual(s.overrides, overrides) || !stockBaseBoolMapsEqual(s.orderExclusionsLocked(currentWorkbook), existingExclusions) || !bytes.Equal(s.rawXLSX, rawSnapshot) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "состояние ведомости изменилось во время подмены; повторите выбор")
		return
	}
	s.wb = &workbookSnapshot
	s.rawXLSX = updated
	s.nameOriginals = nameOriginals
	s.nameOverrides = nameOverrides
	s.stockBaseSubstitutions = stockBaseSubstitutions
	s.report = report
	s.dirtySinceSave = true
	s.epoch.Add(1)
	env := s.buildStateEnvelopeLocked()
	s.mu.Unlock()
	writeJSONForRequest(w, r, http.StatusOK, env)
}

func stockBaseIntMapsEqual(a, b map[int]int) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func stockBaseBoolMapsEqual(a, b map[int]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func (s *AppServer) stockBaseSubstitutionsCopyLocked() map[int]stockBaseSubstitution {
	out := make(map[int]stockBaseSubstitution, len(s.stockBaseSubstitutions))
	for row, substitution := range s.stockBaseSubstitutions {
		out[row] = substitution
	}
	return out
}

// applyStockBaseSubstitutionsLocked restores the article and price values kept
// by the action-history snapshot. Nomenclature text is restored separately by
// applyNameOverridesLocked.
func (s *AppServer) applyStockBaseSubstitutionsLocked(substitutions map[int]stockBaseSubstitution) error {
	if s.wb == nil {
		if len(substitutions) != 0 {
			return fmt.Errorf("ведомость не загружена")
		}
		s.stockBaseSubstitutions = make(map[int]stockBaseSubstitution)
		return nil
	}
	textValues := make(map[int]map[int]string)
	numberValues := make(map[int]map[int]float64)
	skuCol := s.wb.SKUCol
	if skuCol <= 0 {
		skuCol = 3
	}
	priceCol := s.wb.PurchasePriceCol
	if priceCol <= 0 {
		priceCol = 9
	}
	setSKU := func(row int, value string) {
		if textValues[skuCol] == nil {
			textValues[skuCol] = make(map[int]string)
		}
		textValues[skuCol][row] = value
	}
	setPrice := func(row int, value float64) {
		if numberValues[priceCol] == nil {
			numberValues[priceCol] = make(map[int]float64)
		}
		numberValues[priceCol][row] = value
	}
	for row, current := range s.stockBaseSubstitutions {
		setSKU(row, current.OriginalSKU)
		setPrice(row, current.OriginalPrice)
	}
	for row, wanted := range substitutions {
		if s.indexOfExcelRowLocked(row) < 0 || math.IsNaN(wanted.OriginalPrice) || math.IsInf(wanted.OriginalPrice, 0) || math.IsNaN(wanted.CurrentPrice) || math.IsInf(wanted.CurrentPrice, 0) {
			return fmt.Errorf("неверная строка подмены товара")
		}
		setSKU(row, wanted.CurrentSKU)
		setPrice(row, wanted.CurrentPrice)
	}
	updated, err := xlsx.WriteCellOverridesLossless(s.rawXLSX, textValues, numberValues)
	if err != nil {
		return err
	}
	for row, current := range s.stockBaseSubstitutions {
		if idx := s.indexOfExcelRowLocked(row); idx >= 0 {
			s.wb.Items[idx].SKU = current.OriginalSKU
			s.wb.Items[idx].PurchasePrice = current.OriginalPrice
		}
	}
	for row, wanted := range substitutions {
		idx := s.indexOfExcelRowLocked(row)
		s.wb.Items[idx].SKU = wanted.CurrentSKU
		s.wb.Items[idx].PurchasePrice = wanted.CurrentPrice
	}
	s.rawXLSX = updated
	s.stockBaseSubstitutions = make(map[int]stockBaseSubstitution, len(substitutions))
	for row, substitution := range substitutions {
		s.stockBaseSubstitutions[row] = substitution
	}
	return nil
}
