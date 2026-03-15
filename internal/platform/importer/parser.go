package importer

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
)

// ParseCSV reads a CSV file and returns headers and raw row maps.
func ParseCSV(reader io.Reader) ([]string, []map[string]string, error) {
	r := csv.NewReader(reader)
	r.TrimLeadingSpace = true

	headers, err := r.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("read csv headers: %w", err)
	}

	for i, h := range headers {
		headers[i] = strings.TrimSpace(h)
	}

	var rows []map[string]string
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return headers, rows, fmt.Errorf("read csv row: %w", err)
		}

		row := make(map[string]string, len(headers))
		for i, h := range headers {
			if i < len(record) {
				row[h] = strings.TrimSpace(record[i])
			}
		}
		rows = append(rows, row)
	}

	return headers, rows, nil
}

// ApplyMapping converts a raw row using the column mapping to produce a NormalizedProduct.
func ApplyMapping(raw map[string]string, mapping domain.ColumnMapping) domain.NormalizedProduct {
	get := func(logicalField string) string {
		// Find which file column maps to this logical field
		for fileCol, field := range mapping {
			if field == logicalField {
				return raw[fileCol]
			}
		}
		// Fallback: try exact match by logical field name
		return raw[logicalField]
	}

	np := domain.NormalizedProduct{
		Name:     get("name"),
		SKU:      get("sku"),
		Barcode:  get("barcode"),
		Category: get("category"),
	}

	if v := get("base_price"); v != "" {
		np.BasePrice, _ = strconv.ParseFloat(v, 64)
	}
	if v := get("cost_price"); v != "" {
		np.CostPrice, _ = strconv.ParseFloat(v, 64)
	}
	if v := get("reorder_level"); v != "" {
		n, _ := strconv.Atoi(v)
		np.ReorderLevel = n
	}
	if v := get("opening_stock"); v != "" {
		n, _ := strconv.Atoi(v)
		np.OpeningStock = n
	}
	np.BranchCode = get("branch_code")

	return np
}

// ValidateProduct checks a NormalizedProduct and returns error messages.
func ValidateProduct(np domain.NormalizedProduct) []string {
	var errs []string

	if np.Name == "" {
		errs = append(errs, "name is required")
	}
	if np.BasePrice < 0 {
		errs = append(errs, "base_price must not be negative")
	}
	if np.CostPrice < 0 {
		errs = append(errs, "cost_price must not be negative")
	}
	if np.ReorderLevel < 0 {
		errs = append(errs, "reorder_level must not be negative")
	}
	if np.OpeningStock < 0 {
		errs = append(errs, "opening_stock must not be negative")
	}

	return errs
}

// AutoMapping attempts to build a column mapping from file headers using common aliases.
func AutoMapping(headers []string) domain.ColumnMapping {
	aliases := map[string]string{
		"name": "name", "product name": "name", "product_name": "name", "item": "name",
		"sku": "sku", "sku code": "sku", "sku_code": "sku", "product code": "sku",
		"barcode": "barcode", "bar code": "barcode",
		"category": "category", "product category": "category",
		"price": "base_price", "base price": "base_price", "base_price": "base_price", "selling price": "base_price",
		"cost": "cost_price", "cost price": "cost_price", "cost_price": "cost_price",
		"reorder": "reorder_level", "reorder level": "reorder_level", "reorder_level": "reorder_level",
		"stock": "opening_stock", "opening stock": "opening_stock", "opening_stock": "opening_stock", "quantity": "opening_stock", "qty": "opening_stock",
		"branch": "branch_code", "branch code": "branch_code", "branch_code": "branch_code",
	}

	mapping := domain.ColumnMapping{}
	for _, h := range headers {
		lower := strings.ToLower(strings.TrimSpace(h))
		if logical, ok := aliases[lower]; ok {
			mapping[h] = logical
		}
	}
	return mapping
}
