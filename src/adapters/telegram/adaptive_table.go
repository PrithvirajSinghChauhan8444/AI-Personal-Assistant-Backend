package telegram

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

// FormatMarkdownTables identifies Markdown table blocks in text and converts them
// into either compact monospace Unicode box tables or structured mobile card lists.
func FormatMarkdownTables(text string) string {
	lines := strings.Split(text, "\n")
	var result []string
	i := 0

	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Check if this could be the start of a table (contains | and has a following separator row)
		if isTableRow(trimmed) && i+1 < len(lines) && isTableSeparatorRow(strings.TrimSpace(lines[i+1])) {
			var tableLines []string
			tableLines = append(tableLines, trimmed)
			i++
			tableLines = append(tableLines, strings.TrimSpace(lines[i])) // separator
			i++

			for i < len(lines) {
				rowTrimmed := strings.TrimSpace(lines[i])
				if !isTableRow(rowTrimmed) {
					break
				}
				tableLines = append(tableLines, rowTrimmed)
				i++
			}

			formattedTable := renderTable(tableLines)
			result = append(result, formattedTable)
		} else {
			result = append(result, line)
			i++
		}
	}

	return strings.Join(result, "\n")
}

func isTableRow(line string) bool {
	if !strings.Contains(line, "|") {
		return false
	}
	parts := parseRowCells(line)
	return len(parts) >= 2
}

func isTableSeparatorRow(line string) bool {
	if !strings.Contains(line, "|") {
		return false
	}
	cells := parseRowCells(line)
	if len(cells) < 2 {
		return false
	}
	for _, cell := range cells {
		trimmed := strings.Trim(cell, " \t:-")
		if trimmed != "" {
			return false
		}
	}
	return true
}

func parseRowCells(line string) []string {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "|") {
		line = line[1:]
	}
	if strings.HasSuffix(line, "|") {
		line = line[:len(line)-1]
	}

	rawCells := strings.Split(line, "|")
	var cleanCells []string
	for _, c := range rawCells {
		cleanCells = append(cleanCells, strings.TrimSpace(c))
	}
	return cleanCells
}

func renderTable(tableLines []string) string {
	if len(tableLines) < 2 {
		return strings.Join(tableLines, "\n")
	}

	headers := parseRowCells(tableLines[0])
	numCols := len(headers)
	if numCols == 0 {
		return strings.Join(tableLines, "\n")
	}

	var dataRows [][]string
	for _, line := range tableLines[2:] {
		cells := parseRowCells(line)
		for len(cells) < numCols {
			cells = append(cells, "")
		}
		if len(cells) > numCols {
			cells = cells[:numCols]
		}
		dataRows = append(dataRows, cells)
	}

	// Calculate column display widths using runewidth
	colWidths := make([]int, numCols)
	for c, h := range headers {
		w := runewidth.StringWidth(h)
		if w > colWidths[c] {
			colWidths[c] = w
		}
	}
	for _, row := range dataRows {
		for c, cell := range row {
			w := runewidth.StringWidth(cell)
			if w > colWidths[c] {
				colWidths[c] = w
			}
		}
	}

	totalWidth := 1 // leading │
	for _, w := range colWidths {
		totalWidth += w + 2 + 1 // padding space on each side + separator │
	}

	// Adaptive threshold: compact (<=3 columns and total display width <= 42 chars)
	if numCols <= 3 && totalWidth <= 42 {
		return renderUnicodeBoxTable(headers, dataRows, colWidths)
	}

	// Wide table: render as structured mobile cards
	return renderMobileCardTable(headers, dataRows)
}

func renderUnicodeBoxTable(headers []string, rows [][]string, colWidths []int) string {
	var sb strings.Builder
	sb.WriteString("<pre>\n")

	// Top border: ┌───┬───┐
	sb.WriteString("┌")
	for i, w := range colWidths {
		sb.WriteString(strings.Repeat("─", w+2))
		if i < len(colWidths)-1 {
			sb.WriteString("┬")
		}
	}
	sb.WriteString("┐\n")

	// Header row: │ Header 1 │ Header 2 │
	sb.WriteString("│")
	for i, h := range headers {
		sb.WriteString(" ")
		padded := padCell(h, colWidths[i])
		sb.WriteString(escapeTelegramHTML(padded))
		sb.WriteString(" │")
	}
	sb.WriteString("\n")

	// Separator: ├───┼───┤
	sb.WriteString("├")
	for i, w := range colWidths {
		sb.WriteString(strings.Repeat("─", w+2))
		if i < len(colWidths)-1 {
			sb.WriteString("┼")
		}
	}
	sb.WriteString("┤\n")

	// Data rows
	for _, row := range rows {
		sb.WriteString("│")
		for i, cell := range row {
			sb.WriteString(" ")
			padded := padCell(cell, colWidths[i])
			sb.WriteString(escapeTelegramHTML(padded))
			sb.WriteString(" │")
		}
		sb.WriteString("\n")
	}

	// Bottom border: └───┴───┘
	sb.WriteString("└")
	for i, w := range colWidths {
		sb.WriteString(strings.Repeat("─", w+2))
		if i < len(colWidths)-1 {
			sb.WriteString("┴")
		}
	}
	sb.WriteString("┘\n</pre>")

	return sb.String()
}

func renderMobileCardTable(headers []string, rows [][]string) string {
	var sb strings.Builder
	for idx, row := range rows {
		if idx > 0 {
			sb.WriteString("\n")
		}
		title := ""
		if len(row) > 0 && row[0] != "" {
			title = row[0]
		} else {
			title = fmt.Sprintf("Item %d", idx+1)
		}

		sb.WriteString(fmt.Sprintf("📋 <b>%s</b>\n", escapeTelegramHTML(title)))
		startCol := 1
		if len(headers) > 0 && (strings.EqualFold(headers[0], "id") || strings.EqualFold(headers[0], "#")) {
			startCol = 1
		}
		for c := startCol; c < len(row); c++ {
			h := ""
			if c < len(headers) {
				h = headers[c]
			} else {
				h = fmt.Sprintf("Field %d", c+1)
			}
			val := row[c]
			if val == "" {
				val = "—"
			}
			sb.WriteString(fmt.Sprintf("• <b>%s:</b> %s\n", escapeTelegramHTML(h), escapeTelegramHTML(val)))
		}
	}
	return sb.String()
}

func padCell(s string, targetWidth int) string {
	currWidth := runewidth.StringWidth(s)
	if currWidth >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-currWidth)
}
