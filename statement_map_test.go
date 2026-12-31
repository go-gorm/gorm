package gorm_test

import (
	"bytes"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type binaryConditionRecord struct {
	ID   uint
	Data []byte
}

func TestWhereMapBinaryValue(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.AutoMigrate(&binaryConditionRecord{}); err != nil {
		t.Fatal(err)
	}
	var ids []uint
	for _, tc := range []struct {
		name string
		data []byte
	}{{"binary", []byte{0, 1, 255}}, {"empty", []byte{}}, {"nil", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			record := binaryConditionRecord{Data: tc.data}
			if err := db.Create(&record).Error; err != nil {
				t.Fatal(err)
			}
			ids = append(ids, record.ID)
			var got binaryConditionRecord
			if err := db.Where(map[string]interface{}{"data": record.Data}).First(&got).Error; err != nil {
				t.Fatalf("query by binary map value: %v", err)
			}
			if got.ID != record.ID || !bytes.Equal(got.Data, record.Data) {
				t.Fatalf("got %#v, want %#v", got, record)
			}
		})
	}

	if len(ids) < 2 {
		return
	}
	var records []binaryConditionRecord
	if err := db.Where(map[string]interface{}{"id": ids[:2]}).Find(&records).Error; err != nil || len(records) != 2 {
		t.Fatalf("query by ID list: got %d rows, error %v", len(records), err)
	}
}
