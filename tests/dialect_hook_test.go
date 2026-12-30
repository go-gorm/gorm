package tests_test

import (
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type dialectCode string

func (dialectCode) GormDBDataType(*gorm.DB, *schema.Field) string {
	return "varchar(17)"
}

type dialectCodeDetails struct {
	Value dialectCode `gorm:"pg:type:varchar(45);mariadb:type:varchar(55)"`
}

type dialectCodeRow struct {
	ID      uint
	Code    dialectCode        `gorm:"type:text;postgres:type:varchar(44);mysql:type:varchar(54)"`
	Details dialectCodeDetails `gorm:"embedded;embeddedPrefix:detail_"`
	Default dialectCode
	Generic dialectCode `gorm:"type:text"`
	Blank   dialectCode `gorm:"postgres:type:  ;mysql:type: "`
}

func TestDialectTypeOverridesDBDataType(t *testing.T) {
	var width int64
	switch DB.Dialector.Name() {
	case "postgres":
		width = 44
	case "mysql":
		width = 54
	default:
		t.Skip("requires MySQL or PostgreSQL")
	}
	m := DB.Migrator()
	if err := m.DropTable(&dialectCodeRow{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.DropTable(&dialectCodeRow{}); err != nil {
			t.Error(err)
		}
	})
	input := dialectCodeRow{ID: 1, Code: "one", Details: dialectCodeDetails{Value: "two"}, Default: "three", Generic: "four", Blank: "five"}
	for pass := 0; pass < 2; pass++ {
		if err := DB.AutoMigrate(&dialectCodeRow{}); err != nil {
			t.Fatal(err)
		}
		assertDialectWidths(t, m, map[string]int64{"code": width, "detail_value": width + 1, "default": 17, "generic": 17, "blank": 17})
		if pass == 0 {
			if err := DB.Create(&input).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	var got dialectCodeRow
	if err := DB.Take(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got != input {
		t.Fatalf("migration changed values: got %#v, want %#v", got, input)
	}
}

func assertDialectWidths(t *testing.T, m gorm.Migrator, want map[string]int64) {
	t.Helper()
	columns, err := m.ColumnTypes(&dialectCodeRow{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range columns {
		if size, ok := want[c.Name()]; ok {
			if got, valid := c.Length(); !valid || got != size {
				t.Errorf("column %s has length %d (valid=%t), want %d", c.Name(), got, valid, size)
			}
			delete(want, c.Name())
		}
	}
	if len(want) != 0 {
		t.Errorf("missing columns: %v", want)
	}
}
