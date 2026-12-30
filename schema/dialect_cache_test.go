package schema

import (
	"sync"
	"testing"
)

type qualifiedColumn struct {
	Level int16 `gorm:"type:integer;postgres:type:smallint;custom-postgres:type:bigint"`
}

func TestDialectSchemaCacheBoundaries(t *testing.T) {
	var store sync.Map
	for _, tc := range []struct {
		table, dialect string
		want           DataType
	}{
		{"a-custom", "postgres", "smallint"},
		{"a", "custom-postgres", "bigint"},
		{"a", "mysql", "integer"},
		{"a", "", "integer"},
		{"", " Postgres ", "smallint"},
	} {
		s, err := ParseWithSpecialTableNameAndDialect(&qualifiedColumn{}, &store, NamingStrategy{}, tc.table, tc.dialect)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.FieldsByName["Level"].DataType; got != tc.want || (tc.table != "" && s.Table != tc.table) {
			t.Errorf("table %q, dialect %q: got table %q, type %q, want %q", tc.table, tc.dialect, s.Table, got, tc.want)
		}
	}
}

func TestDialectSchemaCacheConcurrent(t *testing.T) {
	var cache sync.Map
	type child struct {
		ID   uint
		Code int16 `gorm:"type:tinyint;postgres:type:smallint"`
	}
	type parent struct {
		ID      uint
		ChildID uint
		Child   child
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for n := 0; n < 32; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			dialect, want := "postgres", DataType("smallint")
			if n%2 != 0 {
				dialect, want = "mysql", "tinyint"
			}
			for i := 0; i < 20; i++ {
				s, err := ParseWithSpecialTableNameAndDialect(&[]*parent{}, &cache, NamingStrategy{}, "", dialect)
				if err != nil {
					t.Error(err)
					return
				}
				childSchema := s.Relationships.Relations["Child"].FieldSchema
				if got := childSchema.FieldsByName["Code"].DataType; got != want {
					t.Errorf("%s child: got %q, want %q", dialect, got, want)
					return
				}
			}
		}(n)
	}
	close(start)
	wg.Wait()
}

func BenchmarkDialectSchemaCacheHit(b *testing.B) {
	for _, dialect := range []string{"", "postgres", "mysql"} {
		b.Run("dialect="+dialect, func(b *testing.B) {
			dest, store, namer := new(qualifiedColumn), new(sync.Map), Namer(NamingStrategy{})
			if _, err := ParseWithSpecialTableNameAndDialect(dest, store, namer, "", dialect); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := ParseWithSpecialTableNameAndDialect(dest, store, namer, "", dialect); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
