package markdown

import (
	"encoding/csv"
	"reflect"
	"strings"
	"testing"
)

func TestCSVCompatibility(t *testing.T) {
	for _, s := range []string{"", "a,b,", "\n,\n\na", "a,\"b\nc\",d\n", "a,\"b\"\"c\",e", "x\"y,\"a\"z", "\"abc", "a,\n,,\n"} {
		r := csv.NewReader(strings.NewReader(s))
		r.LazyQuotes = true
		r.FieldsPerRecord = -1
		want, err := r.ReadAll()
		if got := parseCSV(s); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q want %q (%v)", s, got, want, err)
		}
	}
}
