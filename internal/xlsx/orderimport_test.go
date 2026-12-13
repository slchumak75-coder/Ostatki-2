package xlsx

import (
	"testing"
	"time"
)

func TestSupplierFromOrderFilename(t *testing.T) {
	supplier := `ООО "Ома, БЕЛ"`
	filename := FormatSupplierOrderFilename("Склад Кореличи", supplier, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	filename = `C:\Загрузки\` + filename

	got, ok := SupplierFromOrderFilename(filename)
	want := CleanFilenamePart(supplier)
	if !ok || got != want {
		t.Fatalf("SupplierFromOrderFilename(%q) = %q, %v; want %q, true", filename, got, ok, want)
	}
}

func TestSupplierFromOrderFilenameRejectsUnrecognizedNames(t *testing.T) {
	for _, filename := range []string{
		"заказ.xlsx",
		"Мирсититорг, Поставщик не указан, 08.12.2026.xlsx",
		"Мирсититорг, ООО Ома, сегодня.xlsx",
		"Мирсититорг, ООО Ома, 08.12.2026.xls",
	} {
		if got, ok := SupplierFromOrderFilename(filename); ok || got != "" {
			t.Errorf("SupplierFromOrderFilename(%q) = %q, %v; want empty, false", filename, got, ok)
		}
	}
}
