package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

const maxSKUBarcodeTextRunes = 500

type skuBarcodePair struct {
	SKU     string `json:"sku"`
	Barcode string `json:"barcode"`
}

type skuBarcodeOverrideRequest struct {
	WorkbookID uint64 `json:"workbookId,omitempty"`
	ExcelRow   int    `json:"excelRow"`
	SKU        string `json:"sku"`
	Barcode    string `json:"barcode"`
}

// handleSKUBarcodeOverride changes the article and barcode in both the active
// model and the source XLSX bytes. Keeping the values as text preserves leading
// zeroes when the workbook is saved or exported.
func (s *AppServer) handleSKUBarcodeOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод POST")
		return
	}
	s.touchHeartbeat()
	var req skuBarcodeOverrideRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный запрос: "+err.Error())
		return
	}
	pair, err := cleanSKUBarcodePair(skuBarcodePair{SKU: req.SKU, Barcode: req.Barcode})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wb == nil || s.report == nil || len(s.rawXLSX) == 0 {
		writeError(w, http.StatusBadRequest, "ведомость не загружена")
		return
	}
	if req.WorkbookID != 0 && req.WorkbookID != s.historyWorkbookID.Load() {
		writeError(w, http.StatusConflict, "ведомость изменилась; вставьте артикул и штрихкод ещё раз")
		return
	}
	idx := s.indexOfExcelRowLocked(req.ExcelRow)
	if idx < 0 {
		writeError(w, http.StatusBadRequest, "неверная строка ведомости")
		return
	}
	reportIdx := -1
	for i := range s.report.Items {
		if s.report.Items[i].ExcelRow == req.ExcelRow {
			reportIdx = i
			break
		}
	}
	if reportIdx < 0 {
		writeError(w, http.StatusConflict, "строка ведомости изменилась; повторите вставку")
		return
	}

	current := skuBarcodePair{SKU: s.wb.Items[idx].SKU, Barcode: s.wb.Items[idx].Barcode}
	if pair == current {
		writeJSONForRequest(w, r, http.StatusOK, s.buildStateEnvelopeLocked())
		return
	}

	skuCol := s.wb.SKUCol
	if skuCol <= 0 {
		skuCol = 3
	}
	barcodeCol := s.wb.BarcodeCol
	if barcodeCol <= 0 && pair.Barcode != current.Barcode {
		writeError(w, http.StatusBadRequest, "в ведомости нет отдельного столбца штрихкода")
		return
	}
	if barcodeCol > 0 && barcodeCol == skuCol {
		writeError(w, http.StatusInternalServerError, "в ведомости не удалось определить отдельные столбцы артикула и штрихкода")
		return
	}
	textValues := map[int]map[int]string{skuCol: {req.ExcelRow: pair.SKU}}
	if barcodeCol > 0 {
		textValues[barcodeCol] = map[int]string{req.ExcelRow: pair.Barcode}
	}
	updated, err := xlsx.WriteCellOverridesLossless(s.rawXLSX, textValues, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить артикул и штрихкод в XLSX: "+err.Error())
		return
	}

	// A product replacement already owns the SKU/barcode history for this row.
	// Update that current value rather than layering a second competing override.
	stockBaseSubstitutions := s.stockBaseSubstitutionsCopyLocked()
	if substitution, ok := stockBaseSubstitutions[req.ExcelRow]; ok {
		substitution.CurrentSKU = pair.SKU
		substitution.CurrentBarcode = pair.Barcode
		nameChangedFromOriginal := false
		if originalName, tracked := s.nameOriginals[req.ExcelRow]; tracked {
			nameChangedFromOriginal = s.wb.Items[idx].Name != originalName
		}
		productFieldsUnchanged := substitution.CurrentSKU == substitution.OriginalSKU &&
			substitution.CurrentBarcode == substitution.OriginalBarcode &&
			substitution.CurrentPrice == substitution.OriginalPrice
		if productFieldsUnchanged && !nameChangedFromOriginal {
			delete(stockBaseSubstitutions, req.ExcelRow)
		} else {
			stockBaseSubstitutions[req.ExcelRow] = substitution
		}
		delete(s.skuBarcodeOverrides, req.ExcelRow)
		delete(s.skuBarcodeOriginals, req.ExcelRow)
	} else {
		if s.skuBarcodeOriginals == nil {
			s.skuBarcodeOriginals = make(map[int]skuBarcodePair)
		}
		if _, tracked := s.skuBarcodeOriginals[req.ExcelRow]; !tracked {
			s.skuBarcodeOriginals[req.ExcelRow] = current
		}
		original := s.skuBarcodeOriginals[req.ExcelRow]
		if pair == original {
			delete(s.skuBarcodeOriginals, req.ExcelRow)
			delete(s.skuBarcodeOverrides, req.ExcelRow)
		} else {
			if s.skuBarcodeOverrides == nil {
				s.skuBarcodeOverrides = make(map[int]skuBarcodePair)
			}
			s.skuBarcodeOverrides[req.ExcelRow] = pair
		}
	}

	s.rawXLSX = updated
	s.wb.Items[idx].SKU = pair.SKU
	s.wb.Items[idx].Barcode = pair.Barcode
	s.report.Items[reportIdx].SKU = pair.SKU
	s.report.Items[reportIdx].Barcode = pair.Barcode
	s.stockBaseSubstitutions = stockBaseSubstitutions
	s.dirtySinceSave = true
	s.epoch.Add(1)
	writeJSONForRequest(w, r, http.StatusOK, s.buildStateEnvelopeLocked())
}

func cleanSKUBarcodePair(pair skuBarcodePair) (skuBarcodePair, error) {
	pair.SKU = cleanSKUBarcodeText(pair.SKU)
	pair.Barcode = cleanSKUBarcodeText(pair.Barcode)
	if len([]rune(pair.SKU)) > maxSKUBarcodeTextRunes || len([]rune(pair.Barcode)) > maxSKUBarcodeTextRunes {
		return skuBarcodePair{}, fmt.Errorf("артикул и штрихкод не должны превышать %d символов каждый", maxSKUBarcodeTextRunes)
	}
	return pair, nil
}

func cleanSKUBarcodeText(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	return strings.TrimSpace(value)
}

func (s *AppServer) skuBarcodeOverridesCopyLocked() map[int]skuBarcodePair {
	out := make(map[int]skuBarcodePair, len(s.skuBarcodeOverrides))
	for row, pair := range s.skuBarcodeOverrides {
		out[row] = pair
	}
	return out
}

func (s *AppServer) skuBarcodeOriginalsCopyLocked() map[int]skuBarcodePair {
	out := make(map[int]skuBarcodePair, len(s.skuBarcodeOriginals))
	for row, pair := range s.skuBarcodeOriginals {
		out[row] = pair
	}
	return out
}

// applySKUBarcodeOverridesLocked restores the SKU/barcode state represented by
// an action-history entry. Rows omitted from overrides revert to their tracked
// first values, just like the editable-name history.
func (s *AppServer) applySKUBarcodeOverridesLocked(overrides, originals map[int]skuBarcodePair) error {
	if s.wb == nil || s.report == nil {
		if len(overrides)+len(originals) != 0 {
			return fmt.Errorf("ведомость не загружена")
		}
		s.skuBarcodeOverrides = make(map[int]skuBarcodePair)
		s.skuBarcodeOriginals = make(map[int]skuBarcodePair)
		return nil
	}

	updates := make(map[int]skuBarcodePair, len(s.skuBarcodeOriginals)+len(originals)+len(overrides))
	for row, pair := range s.skuBarcodeOriginals {
		updates[row] = pair
	}
	for row, pair := range originals {
		updates[row] = pair
	}
	for row, pair := range overrides {
		updates[row] = pair
	}
	if len(updates) == 0 {
		s.skuBarcodeOverrides = make(map[int]skuBarcodePair)
		s.skuBarcodeOriginals = make(map[int]skuBarcodePair)
		return nil
	}

	skuCol := s.wb.SKUCol
	if skuCol <= 0 {
		skuCol = 3
	}
	barcodeCol := s.wb.BarcodeCol
	if barcodeCol > 0 && barcodeCol == skuCol {
		return fmt.Errorf("в ведомости не удалось определить отдельные столбцы артикула и штрихкода")
	}
	indexes := make(map[int]int, len(updates))
	reportIndexes := make(map[int]int, len(updates))
	for i := range s.report.Items {
		reportIndexes[s.report.Items[i].ExcelRow] = i
	}
	textValues := map[int]map[int]string{skuCol: make(map[int]string, len(updates))}
	if barcodeCol > 0 {
		textValues[barcodeCol] = make(map[int]string, len(updates))
	}
	for row, value := range updates {
		pair, err := cleanSKUBarcodePair(value)
		if err != nil {
			return fmt.Errorf("строка %d: %w", row, err)
		}
		idx := s.indexOfExcelRowLocked(row)
		if idx < 0 {
			return fmt.Errorf("строка %d отсутствует в ведомости", row)
		}
		if _, ok := reportIndexes[row]; !ok {
			return fmt.Errorf("строка %d отсутствует в расчёте", row)
		}
		if barcodeCol <= 0 && pair.Barcode != s.wb.Items[idx].Barcode {
			return fmt.Errorf("в ведомости нет отдельного столбца штрихкода")
		}
		indexes[row] = idx
		textValues[skuCol][row] = pair.SKU
		if barcodeCol > 0 {
			textValues[barcodeCol][row] = pair.Barcode
		}
		updates[row] = pair
	}

	updated, err := xlsx.WriteCellOverridesLossless(s.rawXLSX, textValues, nil)
	if err != nil {
		return err
	}
	for row, pair := range updates {
		idx := indexes[row]
		s.wb.Items[idx].SKU = pair.SKU
		s.wb.Items[idx].Barcode = pair.Barcode
		reportIdx := reportIndexes[row]
		s.report.Items[reportIdx].SKU = pair.SKU
		s.report.Items[reportIdx].Barcode = pair.Barcode
	}
	s.rawXLSX = updated
	s.skuBarcodeOverrides = make(map[int]skuBarcodePair, len(overrides))
	for row, pair := range overrides {
		cleaned, err := cleanSKUBarcodePair(pair)
		if err != nil {
			return fmt.Errorf("строка %d: %w", row, err)
		}
		s.skuBarcodeOverrides[row] = cleaned
	}
	s.skuBarcodeOriginals = make(map[int]skuBarcodePair, len(originals))
	for row, pair := range originals {
		cleaned, err := cleanSKUBarcodePair(pair)
		if err != nil {
			return fmt.Errorf("исходная строка %d: %w", row, err)
		}
		s.skuBarcodeOriginals[row] = cleaned
	}
	return nil
}
