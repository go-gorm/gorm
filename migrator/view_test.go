package migrator

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

type countingValuer struct {
	calls *int
	err   error
}

func (v countingValuer) Value() (driver.Value, error) {
	*v.calls++
	return `a\b`, v.err
}

func TestViewValue(t *testing.T) {
	var calls int
	got, err := viewValue(countingValuer{calls: &calls})
	if err != nil || got != `a\b` || calls != 1 {
		t.Errorf("viewValue(valuer) = %#v, %v after %d calls, want a\\b, nil after 1 call", got, err, calls)
	}

	calls = 0
	fail := errors.New("value failed")
	if _, err := viewValue(countingValuer{calls: &calls, err: fail}); !errors.Is(err, fail) || calls != 1 {
		t.Errorf("viewValue(failing valuer) = %v after %d calls, want %v after 1 call", err, calls, fail)
	}

	var null *sql.NullString
	if got, err := viewValue(null); err != nil || got != null {
		t.Errorf("viewValue(nil pointer) = %#v, %v, want the nil pointer itself", got, err)
	}
	if got, err := viewValue(42); err != nil || got != 42 {
		t.Errorf("viewValue(42) = %#v, %v", got, err)
	}
}

func TestInlineLiterals(t *testing.T) {
	sql := "SELECT * FROM users WHERE name = ? AND age > ? AND note = '?'"
	literals := []string{`'x\'' OR 1=1 -- '`, `20`}
	cases := []struct {
		name              string
		doubleBackslashes bool
		want              string
	}{
		{"backslash escapes", true, `SELECT * FROM users WHERE name = 'x\\'' OR 1=1 -- ' AND age > 20 AND note = '?'`},
		{"NO_BACKSLASH_ESCAPES", false, `SELECT * FROM users WHERE name = 'x\'' OR 1=1 -- ' AND age > 20 AND note = '?'`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := inlineLiterals(sql, literals, c.doubleBackslashes); got != c.want {
				t.Errorf("inlineLiterals() =\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}
