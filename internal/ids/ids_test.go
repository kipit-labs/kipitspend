package ids

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	id := New()
	if !Valid(id) {
		t.Fatalf("%s not valid", id)
	}
	for _, bad := range []string{"", "nope", strings.ToLower(id), id + "0", "ZZZZZZZZZZZZZZZZZZZZZZZZZZ"} {
		if Valid(bad) {
			t.Errorf("%q valid", bad)
		}
	}
}
