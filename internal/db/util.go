package db

import (
	"strconv"
	"strings"

	"github.com/GouthamSER/KuttuBot-Go/internal/names"
)

func trim(s string) string { return strings.TrimSpace(s) }
func itoa(i int) string    { return strconv.Itoa(i) }

// restoreNames shows full names for already-indexed files too (memory only).
func restoreNames(files []Media) {
	for i := range files {
		files[i].FileName = names.RecoverFullName(files[i].FileName, files[i].Caption)
	}
}

func itoa64(i int64) string { return strconv.FormatInt(i, 10) }
