package migrator

import (
	"database/sql"
	"reflect"
	"testing"
	"time"
)

type nameString string

type stringerID int

func (s stringerID) String() string { return `a\b` }

func TestEscapeBackslashes(t *testing.T) {
	now := time.Now()
	var nilString *string
	str := `x\' OR 1=1 -- `
	cases := []struct {
		name string
		in   interface{}
		want interface{}
	}{
		{"string", `x\' OR 1=1 -- `, `x\\' OR 1=1 -- `},
		{"bytes", []byte(`a\b`), []byte(`a\\b`)},
		{"pointer to string", &str, `x\\' OR 1=1 -- `},
		{"nil pointer", nilString, nilString},
		{"named string", nameString(`a\b`), `a\\b`},
		{"valuer", sql.NullString{String: `a\b`, Valid: true}, `a\\b`},
		{"null valuer", sql.NullString{}, nil},
		{"numeric stringer", stringerID(1), stringerID(1)},
		{"int", 42, 42},
		{"time", now, now},
		{"nil", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := escapeBackslashes(c.in); !reflect.DeepEqual(got, c.want) {
				t.Errorf("escapeBackslashes(%#v) = %#v, want %#v", c.in, got, c.want)
			}
		})
	}
}
