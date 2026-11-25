package markdown

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type tableAlign int

const (
	alignLeft tableAlign = iota
	alignCenter
	alignRight
)

// IsTableRow returns true if line appears to be a Markdown pipe-table row with at least 2 cells.
func IsTableRow(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") {
		return false
	}
	cells := ParseRowCells(trimmed)
	return len(cells) >= 2
}

// IsTableSeparatorRow returns true if line is a valid Markdown table delimiter row (e.g. | :--- | :---: | ---: |).
func IsTableSeparatorRow(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") {
		return false
	}
	cells := ParseRowCells(trimmed)
	if len(cells) < 2 {
		return false
	}
	for _, cell := range cells {
		c := strings.TrimSpace(cell)
		if c == "" {
			return false
		}
		if strings.HasPrefix(c, ":") {
			c = c[1:]
		}
		if strings.HasSuffix(c, ":") {
			c = c[:len(c)-1]
		}
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

// ParseRowCells splits a Markdown table row into trimmed cell strings, respecting escaped pipes (\|).
func ParseRowCells(line string) []string {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "|") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}

	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if s[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func parseAlignments(sepLine string, numCols int) []tableAlign {
	aligns := make([]tableAlign, numCols)
	cells := ParseRowCells(sepLine)
	for i := 0; i < numCols && i < len(cells); i++ {
		c := strings.TrimSpace(cells[i])
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		switch {
		case left && right:
			aligns[i] = alignCenter
		case right:
			aligns[i] = alignRight
		default:
			aligns[i] = alignLeft
		}
	}
	return aligns
}

// renderTable converts accumulated Markdown table lines into an ANSI-styled Unicode box table,
// wrapping cells to fit maxWidth or falling back to stacked cards when extremely narrow.
func renderTable(tableLines []string, maxWidth int) string {
	if len(tableLines) < 2 {
		return strings.Join(tableLines, "\n")
	}

	rawHeaders := ParseRowCells(tableLines[0])
	numCols := len(rawHeaders)
	if numCols == 0 {
		return strings.Join(tableLines, "\n")
	}

	aligns := parseAlignments(tableLines[1], numCols)

	headerStyle := inlineState{bold: true, fg: lipgloss.Color("#38BDF8")}
	headers := make([]string, numCols)
	for c, h := range rawHeaders {
		headers[c] = renderInline(h, headerStyle)
	}

	var dataRows [][]string
	for _, line := range tableLines[2:] {
		rawCells := ParseRowCells(line)
		row := make([]string, numCols)
		for c := 0; c < numCols; c++ {
			if c < len(rawCells) {
				row[c] = renderInline(rawCells[c], inlineState{})
			}
		}
		dataRows = append(dataRows, row)
	}

	// Natural column widths using ANSI-aware display width.
	colWidths := make([]int, numCols)
	for c, h := range headers {
		if w := ansi.StringWidth(h); w > colWidths[c] {
			colWidths[c] = w
		}
	}
	for _, row := range dataRows {
		for c, cell := range row {
			if w := ansi.StringWidth(cell); w > colWidths[c] {
				colWidths[c] = w
			}
		}
	}
	for c := range colWidths {
		if colWidths[c] < 1 {
			colWidths[c] = 1
		}
	}

	totalWidth := 1
	for _, w := range colWidths {
		totalWidth += w + 3 // " " + cell + " │"
	}

	if maxWidth > 0 && totalWidth > maxWidth {
		// Minimum readable column width for box layout is 6 chars (9 chars per col with padding/borders).
		if maxWidth < 1+numCols*9 {
			return renderStackedCards(rawHeaders, dataRows, maxWidth)
		}
		colWidths = shrinkColumnWidths(colWidths, maxWidth-1-numCols*3)
	}

	return renderBoxTable(headers, dataRows, colWidths, aligns)
}

func shrinkColumnWidths(natural []int, available int) []int {
	n := len(natural)
	widths := make([]int, n)
	fixed := make([]bool, n)
	remaining := available
	remainingCols := n

	// Water-filling allocation: keep short columns at natural width, distribute remaining space evenly.
	for remainingCols > 0 {
		share := remaining / remainingCols
		if share < 4 {
			share = 4
		}
		progressed := false
		for i, w := range natural {
			if fixed[i] {
				continue
			}
			if w <= share {
				widths[i] = w
				fixed[i] = true
				remaining -= w
				remainingCols--
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}

	if remainingCols > 0 {
		base := remaining / remainingCols
		extra := remaining % remainingCols
		if base < 4 {
			base = 4
			extra = 0
		}
		for i := range widths {
			if fixed[i] {
				continue
			}
			widths[i] = base
			if extra > 0 {
				widths[i]++
				extra--
			}
		}
	}

	return widths
}

func renderBoxTable(headers []string, rows [][]string, colWidths []int, aligns []tableAlign) string {
	borderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))
	var sb strings.Builder

	writeBorderLine := func(left, mid, right string) {
		var line strings.Builder
		line.WriteString(left)
		for i, w := range colWidths {
			line.WriteString(strings.Repeat("─", w+2))
			if i < len(colWidths)-1 {
				line.WriteString(mid)
			}
		}
		line.WriteString(right)
		sb.WriteString(borderStyle.Render(line.String()))
		sb.WriteByte('\n')
	}

	writeWrappedRow := func(cells []string, isHeader bool) {
		wrapped := make([][]string, len(colWidths))
		rowHeight := 1
		for c, cell := range cells {
			if cell == "" {
				wrapped[c] = []string{""}
				continue
			}
			w := ansi.Wrap(cell, colWidths[c], "")
			parts := strings.Split(w, "\n")
			wrapped[c] = parts
			if len(parts) > rowHeight {
				rowHeight = len(parts)
			}
		}

		for rLine := 0; rLine < rowHeight; rLine++ {
			sb.WriteString(borderStyle.Render("│"))
			for c := range colWidths {
				text := ""
				if rLine < len(wrapped[c]) {
					text = wrapped[c][rLine]
				}
				align := aligns[c]
				if isHeader {
					align = alignLeft
				}
				padded := padANSICell(text, colWidths[c], align)
				sb.WriteByte(' ')
				sb.WriteString(padded)
				sb.WriteByte(' ')
				sb.WriteString(borderStyle.Render("│"))
			}
			sb.WriteByte('\n')
		}
	}

	writeBorderLine("┌", "┬", "┐")
	writeWrappedRow(headers, true)
	writeBorderLine("├", "┼", "┤")
	for _, row := range rows {
		writeWrappedRow(row, false)
	}
	writeBorderLine("└", "┴", "┘")

	return strings.TrimRight(sb.String(), "\n")
}

func renderStackedCards(rawHeaders []string, dataRows [][]string, maxWidth int) string {
	borderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))
	keyStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8"))
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F59E0B"))

	var sb strings.Builder
	for idx, row := range dataRows {
		if idx > 0 {
			sb.WriteByte('\n')
		}
		title := fmt.Sprintf("Row %d", idx+1)
		if len(row) > 0 && strings.TrimSpace(ansi.Strip(row[0])) != "" {
			title = ansi.Strip(row[0])
		}
		sb.WriteString(borderStyle.Render("┌─ ") + titleStyle.Render(title) + "\n")
		for c := 1; c < len(row); c++ {
			h := fmt.Sprintf("Col %d", c+1)
			if c < len(rawHeaders) && rawHeaders[c] != "" {
				h = rawHeaders[c]
			}
			val := row[c]
			if strings.TrimSpace(ansi.Strip(val)) == "" {
				val = "—"
			}
			line := fmt.Sprintf("%s %s", keyStyle.Render(h+":"), val)
			if maxWidth > 4 {
				wrapped := strings.Split(ansi.Wrap(line, maxWidth-2, ""), "\n")
				for _, wl := range wrapped {
					sb.WriteString(borderStyle.Render("│ ") + wl + "\n")
				}
			} else {
				sb.WriteString(borderStyle.Render("│ ") + line + "\n")
			}
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

func padANSICell(s string, targetWidth int, align tableAlign) string {
	w := ansi.StringWidth(s)
	if w >= targetWidth {
		if w > targetWidth {
			return ansi.Truncate(s, targetWidth, "")
		}
		return s
	}
	diff := targetWidth - w
	switch align {
	case alignRight:
		return strings.Repeat(" ", diff) + s
	case alignCenter:
		left := diff / 2
		right := diff - left
		return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
	default:
		return s + strings.Repeat(" ", diff)
	}
}
