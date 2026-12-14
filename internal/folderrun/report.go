package folderrun

import (
	"encoding/csv"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// WriteReport writes one line per file as CSV that Excel opens directly:
// UTF-8 with BOM, separated by semicolons (FR-23).
func WriteReport(w io.Writer, rows []Row) error {
	if _, err := io.WriteString(w, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true
	c.Write([]string{"File", "Output", "Outcome", "Reason", "Size before", "Size after", "Original", "Warnings"}) //nolint:errcheck // Error() below
	for _, r := range rows {
		out, after, original := "", "", "–"
		if r.Output != "" {
			out, after = filepath.Join(filepath.Dir(r.Path), r.Output), strconv.FormatInt(r.After, 10)
		}
		if r.Original != "" {
			original = r.Original
		}
		c.Write([]string{text(r.Path), text(out), r.Outcome, text(r.Reason), //nolint:errcheck
			strconv.FormatInt(r.Before, 10), after, original, text(strings.Join(r.Warnings, " | "))})
	}
	c.Flush()
	return c.Error()
}

// text keeps Excel from running a file name such as "=1+1.pdf" as a formula.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
