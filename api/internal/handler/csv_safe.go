package handler

import (
	"encoding/csv"
	"io"
	"regexp"
	"strings"
)

// safeCSV writes exports that are opened in Excel or Google Sheets. Those
// run any cell starting with = + - @ (or a leading tab/CR) as a formula, and
// names, cities and addresses are typed by anonymous buyers. Such cells get a
// leading apostrophe, which spreadsheets treat as "this is text".
type safeCSV struct{ *csv.Writer }

func newSafeCSV(w io.Writer) safeCSV { return safeCSV{csv.NewWriter(w)} }

func (s safeCSV) Write(record []string) error {
	out := make([]string, len(record))
	for i, cell := range record {
		out[i] = csvCell(cell)
	}
	return s.Writer.Write(out)
}

// plainNumber keeps negative amounts and "+62812…" numbers as they are.
var plainNumber = regexp.MustCompile(`^[+-]?[0-9][0-9.,]*$`)

func csvCell(v string) string {
	trimmed := strings.TrimLeft(v, " ")
	if trimmed == "" || trimmed == "-" || !strings.ContainsRune("=+-@\t\r\n", rune(trimmed[0])) || plainNumber.MatchString(trimmed) {
		return v
	}
	return "'" + v
}
