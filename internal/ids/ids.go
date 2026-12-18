// Package ids makes ULIDs for rows.
package ids

import "github.com/oklog/ulid/v2"

// New is a ULID: sortable by time, for rows.
func New() string {
	return ulid.Make().String()
}
