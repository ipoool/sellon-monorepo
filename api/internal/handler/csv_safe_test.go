package handler

import "testing"

func TestCSVCell(t *testing.T) {
	for in, want := range map[string]string{
		`=HYPERLINK("http://x","klik")`: `'=HYPERLINK("http://x","klik")`,
		"+cmd|' /C calc'!A0":            "'+cmd|' /C calc'!A0",
		"-1+1":                          "'-1+1",
		"@SUM(A1)":                      "'@SUM(A1)",
		"\t=1":                          "'\t=1",
		"  =1":                          "'  =1",
		"Budi Santoso":                  "Budi Santoso",
		"+6281234567890":                "+6281234567890",
		"-15000":                        "-15000",
		"-":                             "-",
		"":                              "",
	} {
		if got := csvCell(in); got != want {
			t.Errorf("csvCell(%q) = %q, want %q", in, got, want)
		}
	}
}
