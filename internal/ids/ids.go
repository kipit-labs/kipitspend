// Package ids makes ULIDs for rows.
package ids

import (
	"strings"

	"github.com/oklog/ulid/v2"
)

// New is a ULID: sortable by time, for rows.
func New() string {
	return ulid.Make().String()
}

// Valid is whether s is a ULID as New makes them.
func Valid(s string) bool {
	_, err := ulid.ParseStrict(s)
	return err == nil && s == strings.ToUpper(s)
}
