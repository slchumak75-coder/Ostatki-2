package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"
)

type cellOverride struct {
	text   *string
	number *float64
}

type worksheetCellRange struct {
	start int
	end   int
	col   int
	open  string
}

// WriteCellOverridesLossless обновляет выбранные текстовые и числовые ячейки
// первой вкладки, сохраняя остальные части исходного XLSX и стили ячеек.
// Номер столбца и строки — 1-based.
func WriteCellOverridesLossless(rawXLSX []byte, textByColumn map[int]map[int]string, numbersByColumn map[int]map[int]float64) ([]byte, error) {
	updatesByRow := make(map[int]map[int]cellOverride)
	for col, values := range textByColumn {
		if col <= 0 {
			return nil, fmt.Errorf("неверный номер текстового столбца: %d", col)
		}
		for row, value := range values {
			if row <= 0 {
				return nil, fmt.Errorf("неверный номер строки для текстового значения: %d", row)
			}
			if updatesByRow[row] == nil {
				updatesByRow[row] = make(map[int]cellOverride)
			}
			v := value
			updatesByRow[row][col] = cellOverride{text: &v}
		}
	}
	for col, values := range numbersByColumn {
		if col <= 0 {
			return nil, fmt.Errorf("неверный номер числового столбца: %d", col)
		}
		for row, value := range values {
			if row <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("неверное числовое значение в строке %d", row)
			}
			if updatesByRow[row] == nil {
				updatesByRow[row] = make(map[int]cellOverride)
			}
			if _, exists := updatesByRow[row][col]; exists {
				return nil, fmt.Errorf("для ячейки %s%d заданы два значения", ColIndexToLetters(col), row)
			}
			v := value
			updatesByRow[row][col] = cellOverride{number: &v}
		}
	}
	if len(updatesByRow) == 0 {
		return rawXLSX, nil
	}

	zr, err := zip.NewReader(bytes.NewReader(rawXLSX), int64(len(rawXLSX)))
	if err != nil {
		return nil, fmt.Errorf("чтение исходного XLSX: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, file := range zr.File {
		files[file.Name] = file
	}
	_, sheetPath, err := resolveFirstSheet(files)
	if err != nil {
		return nil, err
	}
	sheetFile := files[sheetPath]
	if sheetFile == nil {
		return nil, fmt.Errorf("не найден лист %s", sheetPath)
	}
	rawSheet, err := readZipEntry(sheetFile)
	if err != nil {
		return nil, err
	}
	updatedSheet, removedSharedStrings, err := patchWorksheetCellOverrides(rawSheet, updatesByRow)
	if err != nil {
		return nil, err
	}

	var updatedSST []byte
	if removedSharedStrings > 0 && files["xl/sharedStrings.xml"] != nil {
		rawSST, err := readZipEntry(files["xl/sharedStrings.xml"])
		if err != nil {
			return nil, err
		}
		updatedSST = decrementSharedStringCount(rawSST, removedSharedStrings)
	}

	var out bytes.Buffer
	out.Grow(len(rawXLSX) + len(updatesByRow)*128)
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		var data []byte
		switch file.Name {
		case sheetPath:
			data = updatedSheet
		case "xl/sharedStrings.xml":
			if updatedSST != nil {
				data = updatedSST
			}
		}
		if data == nil {
			data, err = readZipEntry(file)
			if err != nil {
				return nil, err
			}
		}
		if err := addZipPart(zw, file.Name, data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func patchWorksheetCellOverrides(rawSheet []byte, updatesByRow map[int]map[int]cellOverride) ([]byte, int, error) {
	src := string(rawSheet)
	var out strings.Builder
	out.Grow(len(src) + len(updatesByRow)*128)
	pending := make(map[int]map[int]cellOverride, len(updatesByRow))
	for row, updates := range updatesByRow {
		pending[row] = updates
	}
	cursor, removedSharedStrings := 0, 0
	for cursor < len(src) {
		rel := strings.Index(src[cursor:], "<row")
		if rel < 0 {
			out.WriteString(src[cursor:])
			break
		}
		start := cursor + rel
		afterTag := start + len("<row")
		if afterTag < len(src) && src[afterTag] != ' ' && src[afterTag] != '>' && src[afterTag] != '\t' && src[afterTag] != '/' {
			out.WriteString(src[cursor:afterTag])
			cursor = afterTag
			continue
		}
		openRel := strings.IndexByte(src[start:], '>')
		if openRel < 0 {
			out.WriteString(src[cursor:])
			break
		}
		openEnd := start + openRel + 1
		rowOpen := src[start:openEnd]
		rowNum, _ := strconv.Atoi(extractAttrFast(rowOpen, "r"))
		updates, wanted := pending[rowNum]
		if !wanted {
			out.WriteString(src[cursor:openEnd])
			cursor = openEnd
			if strings.HasSuffix(rowOpen, "/>") {
				continue
			}
			closeRel := strings.Index(src[cursor:], "</row>")
			if closeRel < 0 {
				out.WriteString(src[cursor:])
				break
			}
			end := cursor + closeRel + len("</row>")
			out.WriteString(src[cursor:end])
			cursor = end
			continue
		}

		if strings.HasSuffix(rowOpen, "/>") {
			out.WriteString(src[cursor:start])
			out.WriteString(strings.TrimSuffix(rowOpen, "/>"))
			out.WriteByte('>')
			updatedBody, removed, err := patchWorksheetRowCells("", rowNum, updates)
			if err != nil {
				return nil, 0, err
			}
			out.WriteString(updatedBody)
			out.WriteString("</row>")
			removedSharedStrings += removed
			delete(pending, rowNum)
			cursor = openEnd
			continue
		}
		closeRel := strings.Index(src[openEnd:], "</row>")
		if closeRel < 0 {
			return nil, 0, fmt.Errorf("строка %d в листе XLSX не закрыта", rowNum)
		}
		bodyEnd := openEnd + closeRel
		end := bodyEnd + len("</row>")
		updatedBody, removed, err := patchWorksheetRowCells(src[openEnd:bodyEnd], rowNum, updates)
		if err != nil {
			return nil, 0, err
		}
		out.WriteString(src[cursor:start])
		out.WriteString(rowOpen)
		out.WriteString(updatedBody)
		out.WriteString("</row>")
		removedSharedStrings += removed
		delete(pending, rowNum)
		cursor = end
	}
	if len(pending) > 0 {
		for row := range pending {
			return nil, 0, fmt.Errorf("строка %d не найдена в листе XLSX", row)
		}
	}
	return []byte(out.String()), removedSharedStrings, nil
}

func patchWorksheetRowCells(body string, row int, updates map[int]cellOverride) (string, int, error) {
	cols := make([]int, 0, len(updates))
	for col := range updates {
		cols = append(cols, col)
	}
	sort.Ints(cols)
	cells, err := worksheetCellRanges(body)
	if err != nil {
		return "", 0, err
	}
	var out strings.Builder
	out.Grow(len(body) + len(updates)*96)
	cursor, updateIdx, removedSharedStrings := 0, 0, 0
	for _, cell := range cells {
		out.WriteString(body[cursor:cell.start])
		for updateIdx < len(cols) && cols[updateIdx] < cell.col {
			out.WriteString(renderWorksheetCell(cols[updateIdx], row, updates[cols[updateIdx]], ""))
			updateIdx++
		}
		if updateIdx < len(cols) && cols[updateIdx] == cell.col {
			if extractAttrFast(cell.open, "t") == "s" {
				removedSharedStrings++
			}
			out.WriteString(renderWorksheetCell(cell.col, row, updates[cell.col], cell.open))
			updateIdx++
		} else {
			out.WriteString(body[cell.start:cell.end])
		}
		cursor = cell.end
	}
	for updateIdx < len(cols) {
		out.WriteString(renderWorksheetCell(cols[updateIdx], row, updates[cols[updateIdx]], ""))
		updateIdx++
	}
	out.WriteString(body[cursor:])
	return out.String(), removedSharedStrings, nil
}

func worksheetCellRanges(body string) ([]worksheetCellRange, error) {
	cells := make([]worksheetCellRange, 0, 16)
	for search := 0; search < len(body); {
		rel := strings.Index(body[search:], "<c")
		if rel < 0 {
			break
		}
		start := search + rel
		afterTag := start + 2
		if afterTag < len(body) && body[afterTag] != ' ' && body[afterTag] != '>' && body[afterTag] != '/' && body[afterTag] != '\t' {
			search = afterTag
			continue
		}
		openRel := strings.IndexByte(body[start:], '>')
		if openRel < 0 {
			return nil, fmt.Errorf("некорректный тег ячейки в строке листа")
		}
		openEnd := start + openRel + 1
		open := body[start:openEnd]
		ref := extractAttrFast(open, "r")
		col := LettersToColIndex(ref)
		end := openEnd
		if !strings.HasSuffix(open, "/>") {
			closeRel := strings.Index(body[openEnd:], "</c>")
			if closeRel < 0 {
				return nil, fmt.Errorf("ячейка %s не закрыта", ref)
			}
			end = openEnd + closeRel + len("</c>")
		}
		cells = append(cells, worksheetCellRange{start: start, end: end, col: col, open: open})
		search = end
	}
	return cells, nil
}

func renderWorksheetCell(col, row int, value cellOverride, oldOpen string) string {
	ref := ColIndexToLetters(col) + strconv.Itoa(row)
	styleAttr := ""
	if style := extractAttrFast(oldOpen, "s"); style != "" {
		styleAttr = ` s="` + style + `"`
	}
	if value.text != nil {
		preserve := ""
		if strings.TrimSpace(*value.text) != *value.text || strings.ContainsAny(*value.text, "\n\r\t") {
			preserve = ` xml:space="preserve"`
		}
		return `<c r="` + ref + `"` + styleAttr + ` t="inlineStr"><is><t` + preserve + `>` + html.EscapeString(*value.text) + `</t></is></c>`
	}
	if value.number == nil || math.IsNaN(*value.number) || math.IsInf(*value.number, 0) {
		return `<c r="` + ref + `"` + styleAttr + `><v>0</v></c>`
	}
	number := strconv.FormatFloat(*value.number, 'f', -1, 64)
	return `<c r="` + ref + `"` + styleAttr + `><v>` + number + `</v></c>`
}
