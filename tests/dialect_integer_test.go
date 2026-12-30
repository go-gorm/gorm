package tests_test

import (
	"strings"
	"testing"
)

type dialectInteger struct {
	ID        uint  `gorm:"primaryKey"`
	Level     int16 `gorm:"type:tinyint;postgres:type:smallint"`
	Quota     int16 `gorm:"type:smallint;mysql:type:tinyint;postgres:type:  "`
	Threshold int16 `gorm:"mysql:type:smallint;postgres:type:smallint"`
}

func TestDialectIntegerMigration(t *testing.T) {
	dialect := DB.Dialector.Name()
	if dialect != "mysql" && dialect != "postgres" {
		t.Skip("requires the MySQL or PostgreSQL migrator")
	}
	m := DB.Migrator()
	if err := m.DropTable(&dialectInteger{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.DropTable(&dialectInteger{}); err != nil {
			t.Error(err)
		}
	})
	for i := 0; i < 2; i++ {
		if err := DB.AutoMigrate(&dialectInteger{}); err != nil {
			t.Fatal(err)
		}
		columns, err := m.ColumnTypes(&dialectInteger{})
		if err != nil {
			t.Fatal(err)
		}
		actual := map[string]string{}
		for _, ct := range columns {
			actual[ct.Name()] = strings.ToLower(ct.DatabaseTypeName())
		}
		for _, name := range []string{"level", "quota", "threshold"} {
			want := "smallint"
			if dialect == "mysql" && name != "threshold" {
				want = "tinyint"
			}
			got := actual[name]
			if dialect == "postgres" && got == "int2" {
				got = "smallint"
			}
			if got != want {
				t.Errorf("migration %d: %s.%s is %q, want %q", i, dialect, name, got, want)
			}
		}
		if i == 0 {
			row := dialectInteger{Level: -128, Quota: 127, Threshold: 32000}
			if err := DB.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	var row dialectInteger
	if err := DB.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Level != -128 || row.Quota != 127 || row.Threshold != 32000 {
		t.Fatalf("migration changed values: %+v", row)
	}
}
