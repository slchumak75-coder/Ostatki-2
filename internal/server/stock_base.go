package server

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/slchumak75-sketch/Ostatki-2/internal/forecast"
	"github.com/slchumak75-sketch/Ostatki-2/internal/model"
	"github.com/slchumak75-sketch/Ostatki-2/internal/xlsx"
)

// Встроенная база остаётся запасным вариантом; загруженная пользователем база
// хранится отдельно в каталоге данных приложения.
//
//go:embed "data/Экспорт тд комплект.xlsx"
var embeddedStockBase embed.FS

const maxStockBaseUploadBytes = 64 << 20

var stockBaseCache struct {
	once  sync.Once
	items []xlsx.StockBaseItem
	err   error
}

type stockBaseFileMetadata struct {
	FileName string `json:"fileName"`
	SavedAt  string `json:"savedAt,omitempty"`
}

type stockBaseSubstitution struct {
	OriginalSKU     string  `json:"originalSku"`
	CurrentSKU      string  `json:"currentSku"`
	OriginalBarcode string  `json:"originalBarcode,omitempty"`
	CurrentBarcode  string  `json:"currentBarcode,omitempty"`
	OriginalPrice   float64 `json:"originalPrice"`
	CurrentPrice    float64 `json:"currentPrice"`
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

func cloneStockBaseItems(items []xlsx.StockBaseItem) []xlsx.StockBaseItem {
	return append([]xlsx.StockBaseItem(nil), items...)
}

func (s *AppServer) stockBaseStoragePaths() (string, string, error) {
	s.mu.RLock()
	customDir := strings.TrimSpace(s.customSaveDir)
	s.mu.RUnlock()

	var dir string
	if customDir != "" {
		dir = filepath.Join(customDir, "stock-base")
	} else {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", "", fmt.Errorf("не удалось определить каталог пользовательских данных: %w", err)
		}
		dir = filepath.Join(configDir, "Ostatki2", "stock-base")
	}
	return filepath.Join(dir, "uploaded.xlsx"), filepath.Join(dir, "metadata.json"), nil
}

func stockBaseDisplayFileName(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	name := filepath.Base(value)
	if name == "" || name == "." || name == "/" {
		return "Загруженная база.xlsx"
	}
	return name
}

func readStockBaseFileMetadata(metadataPath string, fileInfo os.FileInfo) (fileName, savedAt string) {
	fileName = "Загруженная база.xlsx"
	if metadataRaw, err := os.ReadFile(metadataPath); err == nil {
		var metadata stockBaseFileMetadata
		if json.Unmarshal(metadataRaw, &metadata) == nil {
			if strings.TrimSpace(metadata.FileName) != "" {
				fileName = stockBaseDisplayFileName(metadata.FileName)
			}
			savedAt = strings.TrimSpace(metadata.SavedAt)
		}
	}
	if savedAt == "" && fileInfo != nil {
		savedAt = fileInfo.ModTime().Format(time.RFC3339)
	}
	return fileName, savedAt
}

func writeStockBaseFileAtomically(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".stock-base-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := file.Name()
	defer os.Remove(tmpPath)
	if _, err = file.Write(raw); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (s *AppServer) storeUploadedStockBase(raw []byte, fileName string, items []xlsx.StockBaseItem) (string, error) {
	s.stockBaseMu.Lock()
	defer s.stockBaseMu.Unlock()

	filePath, metadataPath, err := s.stockBaseStoragePaths()
	if err != nil {
		return "", err
	}
	savedAt := time.Now().Format(time.RFC3339)
	metadata, err := json.Marshal(stockBaseFileMetadata{FileName: fileName, SavedAt: savedAt})
	if err != nil {
		return "", err
	}
	if err = writeStockBaseFileAtomically(filePath, raw); err != nil {
		return "", fmt.Errorf("не удалось сохранить загруженную базу: %w", err)
	}
	if err = writeStockBaseFileAtomically(metadataPath, metadata); err != nil {
		return "", fmt.Errorf("не удалось сохранить имя загруженной базы: %w", err)
	}
	s.stockBaseItems = cloneStockBaseItems(items)
	s.stockBaseFileName = fileName
	s.stockBaseSavedAt = savedAt
	s.stockBaseCatalogLoaded = true
	return savedAt, nil
}

func (s *AppServer) stockBaseCatalogSnapshot() ([]xlsx.StockBaseItem, string, string, error) {
	s.stockBaseMu.RLock()
	if s.stockBaseCatalogLoaded {
		items, fileName, savedAt := cloneStockBaseItems(s.stockBaseItems), s.stockBaseFileName, s.stockBaseSavedAt
		s.stockBaseMu.RUnlock()
		return items, fileName, savedAt, nil
	}
	s.stockBaseMu.RUnlock()

	s.stockBaseMu.Lock()
	defer s.stockBaseMu.Unlock()
	if s.stockBaseCatalogLoaded {
		return cloneStockBaseItems(s.stockBaseItems), s.stockBaseFileName, s.stockBaseSavedAt, nil
	}

	filePath, metadataPath, pathErr := s.stockBaseStoragePaths()
	if pathErr == nil {
		raw, readErr := os.ReadFile(filePath)
		if readErr == nil {
			items, parseErr := xlsx.ParseStockBaseBytes(raw)
			if parseErr != nil {
				return nil, "", "", fmt.Errorf("не удалось прочитать сохранённую базу товаров: %w", parseErr)
			}
			fileInfo, _ := os.Stat(filePath)
			fileName, savedAt := readStockBaseFileMetadata(metadataPath, fileInfo)
			s.stockBaseItems = items
			s.stockBaseFileName = fileName
			s.stockBaseSavedAt = savedAt
			s.stockBaseCatalogLoaded = true
			return cloneStockBaseItems(items), fileName, savedAt, nil
		}
		if !os.IsNotExist(readErr) {
			return nil, "", "", fmt.Errorf("не удалось прочитать сохранённую базу товаров: %w", readErr)
		}
	}

	items, err := loadStockBaseCatalog()
	if err != nil {
		return nil, "", "", err
	}
	s.stockBaseItems = cloneStockBaseItems(items)
	s.stockBaseFileName = "Экспорт тд комплект.xlsx"
	s.stockBaseSavedAt = ""
	s.stockBaseCatalogLoaded = true
	return cloneStockBaseItems(items), s.stockBaseFileName, s.stockBaseSavedAt, nil
}

func (s *AppServer) stockBaseStatusSnapshot() (bool, string, string, error) {
	s.stockBaseMu.RLock()
	if s.stockBaseCatalogLoaded {
		loaded := len(s.stockBaseItems) > 0
		fileName, savedAt := s.stockBaseFileName, s.stockBaseSavedAt
		s.stockBaseMu.RUnlock()
		if loaded && strings.TrimSpace(fileName) == "" {
			fileName = "Экспорт тд комплект.xlsx"
		}
		if loaded && savedAt == "" {
			if filePath, metadataPath, err := s.stockBaseStoragePaths(); err == nil {
				if info, statErr := os.Stat(filePath); statErr == nil && !info.IsDir() && info.Size() > 0 {
					_, savedAt = readStockBaseFileMetadata(metadataPath, info)
					if savedAt != "" {
						s.stockBaseMu.Lock()
						if s.stockBaseCatalogLoaded && s.stockBaseSavedAt == "" {
							s.stockBaseSavedAt = savedAt
						}
						s.stockBaseMu.Unlock()
					}
				}
			}
		}
		return loaded, fileName, savedAt, nil
	}
	s.stockBaseMu.RUnlock()

	filePath, metadataPath, pathErr := s.stockBaseStoragePaths()
	if pathErr == nil {
		info, statErr := os.Stat(filePath)
		if statErr == nil {
			if info.IsDir() || info.Size() == 0 {
				return false, "", "", nil
			}
			fileName, savedAt := readStockBaseFileMetadata(metadataPath, info)
			return true, fileName, savedAt, nil
		}
		if !os.IsNotExist(statErr) {
			return false, "", "", fmt.Errorf("не удалось проверить сохранённую базу товаров: %w", statErr)
		}
	}

	if raw, err := embeddedStockBase.ReadFile("data/Экспорт тд комплект.xlsx"); err == nil {
		return len(raw) > 0, "Экспорт тд комплект.xlsx", "", nil
	} else {
		return false, "", "", fmt.Errorf("не удалось прочитать встроенную базу товаров: %w", err)
	}
}

func (s *AppServer) handleStockBaseStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод GET")
		return
	}
	s.touchHeartbeat()
	loaded, fileName, savedAt, err := s.stockBaseStatusSnapshot()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONForRequest(w, r, http.StatusOK, map[string]any{"loaded": loaded, "fileName": fileName, "savedAt": savedAt})
}

func (s *AppServer) handleStockBaseCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод GET")
		return
	}
	s.touchHeartbeat()
	items, fileName, savedAt, err := s.stockBaseCatalogSnapshot()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONForRequest(w, r, http.StatusOK, map[string]any{"items": items, "fileName": fileName, "savedAt": savedAt})
}

func (s *AppServer) handleStockBaseUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "требуется метод POST")
		return
	}
	s.touchHeartbeat()
	r.Body = http.MaxBytesReader(w, r.Body, maxStockBaseUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, "не удалось прочитать файл базы: "+err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "выберите XLSX-файл базы")
		return
	}
	defer file.Close()
	fileName := stockBaseDisplayFileName(header.Filename)
	if !strings.EqualFold(filepath.Ext(fileName), ".xlsx") {
		writeError(w, http.StatusBadRequest, "база должна быть файлом .xlsx")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxStockBaseUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать XLSX-файл: "+err.Error())
		return
	}
	if int64(len(raw)) > maxStockBaseUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "размер базы превышает 64 МБ")
		return
	}
	items, err := xlsx.ParseStockBaseBytes(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось разобрать XLSX базы: "+err.Error())
		return
	}
	savedAt, err := s.storeUploadedStockBase(raw, fileName, items)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONForRequest(w, r, http.StatusOK, map[string]any{"fileName": fileName, "items": len(items), "savedAt": savedAt})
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
	catalog, _, _, err := s.stockBaseCatalogSnapshot()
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
	if !xlsx.IsTDKomplektSupplier(s.wb.Items[idx].Supplier) {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "сверка с базой доступна только для поставщика «ТД Комплект»")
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
	barcodeCol := s.wb.BarcodeCol
	row := req.ExcelRow
	name := strings.TrimSpace(selected.Name)
	vendorCode := strings.TrimSpace(selected.VendorCode)
	if nameCol == skuCol || nameCol == priceCol || skuCol == priceCol {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "в ведомости не удалось определить отдельные колонки названия, артикула и цены")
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
	nameChangedFromOriginal := false
	if original, tracked := nameOriginals[row]; tracked {
		nameChangedFromOriginal = name != original
		if !nameChangedFromOriginal {
			delete(nameOverrides, row)
		} else {
			nameOverrides[row] = name
		}
	}
	stockBaseSubstitutions := s.stockBaseSubstitutionsCopyLocked()
	sub, tracked := stockBaseSubstitutions[row]
	if !tracked {
		sub.OriginalSKU = item.SKU
		sub.OriginalBarcode = item.Barcode
		sub.OriginalPrice = item.PurchasePrice
	}
	sub.CurrentSKU = vendorCode
	sub.CurrentPrice = selected.PriceWholesale
	sub.CurrentBarcode = strings.TrimSpace(selected.Barcode)
	barcode := sub.CurrentBarcode
	productFieldsUnchanged := sub.CurrentSKU == sub.OriginalSKU && sub.CurrentPrice == sub.OriginalPrice && sub.CurrentBarcode == sub.OriginalBarcode
	if productFieldsUnchanged && !nameChangedFromOriginal {
		delete(stockBaseSubstitutions, row)
	} else {
		stockBaseSubstitutions[row] = sub
	}
	textValues := map[int]map[int]string{
		nameCol: {row: name},
		skuCol:  {row: vendorCode},
	}
	if barcodeCol > 0 {
		textValues[barcodeCol] = map[int]string{row: barcode}
	}
	updated, err := xlsx.WriteCellOverridesLossless(rawSnapshot, textValues,
		map[int]map[int]float64{priceCol: {row: selected.PriceWholesale}},
	)
	if err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "не удалось обновить строку в XLSX: "+err.Error())
		return
	}
	item.Name = name
	item.SKU = vendorCode
	item.Barcode = barcode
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
	delete(s.skuBarcodeOverrides, row)
	delete(s.skuBarcodeOriginals, row)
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

func (s *AppServer) stockBaseReplacementRowsCopyLocked() map[int]bool {
	if len(s.stockBaseSubstitutions) == 0 {
		return nil
	}
	out := make(map[int]bool, len(s.stockBaseSubstitutions))
	for row := range s.stockBaseSubstitutions {
		out[row] = true
	}
	return out
}

// applyStockBaseSubstitutionsLocked restores article, barcode and price values
// kept by the action-history snapshot. Nomenclature text is restored separately
// by applyNameOverridesLocked.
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
	barcodeCol := s.wb.BarcodeCol
	setSKU := func(row int, value string) {
		if textValues[skuCol] == nil {
			textValues[skuCol] = make(map[int]string)
		}
		textValues[skuCol][row] = value
	}
	setBarcode := func(row int, value string) {
		if barcodeCol <= 0 {
			return
		}
		if textValues[barcodeCol] == nil {
			textValues[barcodeCol] = make(map[int]string)
		}
		textValues[barcodeCol][row] = value
	}
	setPrice := func(row int, value float64) {
		if numberValues[priceCol] == nil {
			numberValues[priceCol] = make(map[int]float64)
		}
		numberValues[priceCol][row] = value
	}
	for row, current := range s.stockBaseSubstitutions {
		setSKU(row, current.OriginalSKU)
		setBarcode(row, current.OriginalBarcode)
		setPrice(row, current.OriginalPrice)
	}
	for row, wanted := range substitutions {
		if s.indexOfExcelRowLocked(row) < 0 || math.IsNaN(wanted.OriginalPrice) || math.IsInf(wanted.OriginalPrice, 0) || math.IsNaN(wanted.CurrentPrice) || math.IsInf(wanted.CurrentPrice, 0) {
			return fmt.Errorf("неверная строка подмены товара")
		}
		setSKU(row, wanted.CurrentSKU)
		setBarcode(row, wanted.CurrentBarcode)
		setPrice(row, wanted.CurrentPrice)
	}
	updated, err := xlsx.WriteCellOverridesLossless(s.rawXLSX, textValues, numberValues)
	if err != nil {
		return err
	}
	for row, current := range s.stockBaseSubstitutions {
		if idx := s.indexOfExcelRowLocked(row); idx >= 0 {
			s.wb.Items[idx].SKU = current.OriginalSKU
			s.wb.Items[idx].Barcode = current.OriginalBarcode
			s.wb.Items[idx].PurchasePrice = current.OriginalPrice
		}
	}
	for row, wanted := range substitutions {
		idx := s.indexOfExcelRowLocked(row)
		s.wb.Items[idx].SKU = wanted.CurrentSKU
		s.wb.Items[idx].Barcode = wanted.CurrentBarcode
		s.wb.Items[idx].PurchasePrice = wanted.CurrentPrice
	}
	s.rawXLSX = updated
	s.stockBaseSubstitutions = make(map[int]stockBaseSubstitution, len(substitutions))
	for row, substitution := range substitutions {
		s.stockBaseSubstitutions[row] = substitution
	}
	return nil
}
