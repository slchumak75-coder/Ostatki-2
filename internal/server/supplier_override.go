package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/slchumak75-sketch/Ostatki-2/internal/forecast"
)

// Подмена поставщика в отдельно взятой строке ведомости.
// Текущее значение хранится в wb.Items, а сохранённая ведомость записывает пару
// текущего и исходного поставщика в свой JSON-снимок; supplierOriginals также
// используется для отмены подмены и истории действий.

type supplierOverrideRequest struct {
	ExcelRow int    `json:"excelRow"`
	Supplier string `json:"supplier"` // пусто = вернуть исходного поставщика строки
}

// setSupplierOverrideLocked assigns a supplier while keeping the row's
// original value available for the UI and action-history undo. Caller holds s.mu.
func (s *AppServer) setSupplierOverrideLocked(excelRow, index int, supplier string) bool {
	if s.wb == nil || index < 0 || index >= len(s.wb.Items) {
		return false
	}
	supplier = strings.TrimSpace(supplier)
	current := s.wb.Items[index].Supplier
	if supplier == "" {
		original, tracked := s.supplierOriginals[excelRow]
		if !tracked {
			return false
		}
		s.wb.Items[index].Supplier = original
		delete(s.supplierOriginals, excelRow)
		return true
	}
	if supplier == current {
		return false
	}
	original, tracked := s.supplierOriginals[excelRow]
	if !tracked {
		original = current
	}
	if supplier == original {
		s.wb.Items[index].Supplier = original
		delete(s.supplierOriginals, excelRow)
	} else {
		if s.supplierOriginals == nil {
			s.supplierOriginals = make(map[int]string)
		}
		s.supplierOriginals[excelRow] = original
		s.wb.Items[index].Supplier = supplier
	}
	return true
}

func (s *AppServer) handleSupplierOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод POST")
		return
	}
	s.touchHeartbeat()
	var req supplierOverrideRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный запрос: "+err.Error())
		return
	}
	req.Supplier = strings.TrimSpace(req.Supplier)

	s.mu.Lock()
	if s.wb == nil || s.report == nil {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "ведомость не загружена")
		return
	}
	idx := -1
	for i := range s.wb.Items {
		if s.wb.Items[i].ExcelRow == req.ExcelRow {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "неверная строка ведомости")
		return
	}
	changed := s.setSupplierOverrideLocked(req.ExcelRow, idx, req.Supplier)
	if !changed {
		env := s.buildStateEnvelopeLocked()
		s.mu.Unlock()
		writeJSONForRequest(w, r, http.StatusOK, env)
		return
	}
	overridesCopy := make(map[int]int, len(s.overrides))
	for k, v := range s.overrides {
		overridesCopy[k] = v
	}
	wb := s.wb
	// Supplier changes are made in-place under s.mu. Recalculate against a
	// private copy so a concurrent edit to wb.Items cannot race with the
	// forecast's reads after the lock is released.
	workbookSnapshot := *wb
	workbookSnapshot.Items = append(wb.Items[:0:0], wb.Items...)
	params := s.params
	excludedRows := s.orderExclusionsLocked(wb)
	epoch := s.epoch.Add(1)
	s.dirtySinceSave = true
	s.mu.Unlock()

	rep := forecast.CalculateExplicit(&workbookSnapshot, params, overridesCopy, excludedRows)

	s.mu.Lock()
	if s.wb != wb || s.epoch.Load() != epoch {
		env := s.buildStateEnvelopeLocked()
		s.mu.Unlock()
		writeJSONForRequest(w, r, http.StatusOK, env)
		return
	}
	s.report = rep
	env := s.buildStateEnvelopeLocked()
	s.mu.Unlock()
	writeJSONForRequest(w, r, http.StatusOK, env)
}

// applySupplierSubstitutionsLocked синхронизирует книгу с набором подмен
// (используется восстановлением истории): сначала все подменённые строки
// возвращаются к исходным поставщикам, затем применяются подмены снимка.
func (s *AppServer) applySupplierSubstitutionsLocked(subs map[int]supplierSubstitution) bool {
	for row := range s.supplierOriginals {
		if idx := s.indexOfExcelRowLocked(row); idx >= 0 {
			s.wb.Items[idx].Supplier = s.supplierOriginals[row]
		}
	}
	s.supplierOriginals = make(map[int]string, len(subs))
	for row, sub := range subs {
		idx := s.indexOfExcelRowLocked(row)
		if idx < 0 {
			return false
		}
		if sub.Original == "" && sub.Current == "" {
			return false
		}
		s.wb.Items[idx].Supplier = sub.Current
		s.supplierOriginals[row] = sub.Original
	}
	return true
}

func (s *AppServer) indexOfExcelRowLocked(excelRow int) int {
	for i := range s.wb.Items {
		if s.wb.Items[i].ExcelRow == excelRow {
			return i
		}
	}
	return -1
}

// supplierOriginalsCopyLocked возвращает копию карты исходных поставщиков
// подменённых строк (nil безопасно превращается в пустую карту).
func (s *AppServer) supplierOriginalsCopyLocked() map[int]string {
	copy := make(map[int]string, len(s.supplierOriginals))
	for row, original := range s.supplierOriginals {
		copy[row] = original
	}
	return copy
}
