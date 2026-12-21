package schema

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

func TestRemoveSettingFromTag(t *testing.T) {
	tags := map[string]string{
		`gorm:"before:value;column:db;after:value" other:"before:value;column:db;after:value"`:  `gorm:"before:value;after:value" other:"before:value;column:db;after:value"`,
		`gorm:"before:value;column:db;" other:"before:value;column:db;after:value"`:             `gorm:"before:value;" other:"before:value;column:db;after:value"`,
		`gorm:"before:value;column:db" other:"before:value;column:db;after:value"`:              `gorm:"before:value;" other:"before:value;column:db;after:value"`,
		`gorm:"column:db" other:"before:value;column:db;after:value"`:                           `gorm:"" other:"before:value;column:db;after:value"`,
		`gorm:"before:value;column:db ;after:value" other:"before:value;column:db;after:value"`: `gorm:"before:value;after:value" other:"before:value;column:db;after:value"`,
		`gorm:"before:value;column:db; after:value" other:"before:value;column:db;after:value"`: `gorm:"before:value; after:value" other:"before:value;column:db;after:value"`,
		`gorm:"before:value;column; after:value" other:"before:value;column:db;after:value"`:    `gorm:"before:value; after:value" other:"before:value;column:db;after:value"`,
	}

	for k, v := range tags {
		if string(removeSettingFromTag(reflect.StructTag(k), "column")) != v {
			t.Errorf("%v after removeSettingFromTag should equal %v, but got %v", k, v, removeSettingFromTag(reflect.StructTag(k), "column"))
		}
	}
}

func TestParseTagSettingWithDoubleQuoteEscape(t *testing.T) {
	tag := `gorm:"expression:to_tsvector('english', \"Name\")"`
	settings := ParseTagSetting(reflect.StructTag(tag).Get("gorm"), ";")
	if v, ok := settings["EXPRESSION"]; !ok || v != `to_tsvector('english', "Name")` {
		t.Errorf("ParseTagSetting did not handle escaped double quotes correctly: got %#v", v)
	}
}

func TestGetIdentityFieldValuesMapWithMap(t *testing.T) {
	type User struct {
		ID   uint `gorm:"primaryKey"`
		Name string
	}
	type Membership struct {
		TenantID uint `gorm:"primaryKey"`
		UserID   uint `gorm:"primaryKey"`
	}

	userSchema, err := Parse(&User{}, &sync.Map{}, NamingStrategy{})
	if err != nil {
		t.Fatalf("failed to parse User schema: %v", err)
	}
	membershipSchema, err := Parse(&Membership{}, &sync.Map{}, NamingStrategy{})
	if err != nil {
		t.Fatalf("failed to parse Membership schema: %v", err)
	}

	cases := []struct {
		name   string
		fields []*Field
		value  interface{}
		want   []interface{}
	}{
		{
			name:   "keyed by DBName",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": uint(42)},
			want:   []interface{}{uint(42)},
		},
		{
			name:   "keyed by field Name",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"ID": uint(42)},
			want:   []interface{}{uint(42)},
		},
		{
			name:   "pointer to map keyed by field Name",
			fields: userSchema.PrimaryFields,
			value:  &map[string]interface{}{"ID": uint(42)},
			want:   []interface{}{uint(42)},
		},
		{
			name:   "zero DBName value in typed map falls back to non-zero field Name value",
			fields: userSchema.PrimaryFields,
			value:  map[string]uint{"id": 0, "ID": 42},
			want:   []interface{}{uint(42)},
		},
		{
			name:   "boxed zero DBName value is not treated as missing",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": uint(0), "ID": uint(42)},
			want:   []interface{}{uint(0)},
		},
		{
			name:   "non-zero DBName value wins over field Name value",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": uint(7), "ID": uint(42)},
			want:   []interface{}{uint(7)},
		},
		{
			name:   "zero DBName value without field Name is kept",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": uint(0)},
			want:   []interface{}{uint(0)},
		},
		{
			name:   "missing both DBName and field Name",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"name": "jinzhu"},
			want:   []interface{}{nil},
		},
		{
			name:   "empty map",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{},
			want:   []interface{}{nil},
		},
		{
			name:   "nil value stored in map",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": nil},
			want:   []interface{}{nil},
		},
		{
			name:   "nil value under DBName falls back to field Name",
			fields: userSchema.PrimaryFields,
			value:  map[string]interface{}{"id": nil, "ID": uint(42)},
			want:   []interface{}{uint(42)},
		},
		{
			name:   "composite key with mixed DBName and field Name keys",
			fields: membershipSchema.PrimaryFields,
			value:  map[string]interface{}{"tenant_id": uint(1), "UserID": uint(2)},
			want:   []interface{}{uint(1), uint(2)},
		},
		{
			name:   "composite key with a missing key",
			fields: membershipSchema.PrimaryFields,
			value:  map[string]interface{}{"tenant_id": uint(1)},
			want:   []interface{}{uint(1), nil},
		},
		{
			name:   "composite key with a nil value",
			fields: membershipSchema.PrimaryFields,
			value:  map[string]interface{}{"tenant_id": uint(1), "user_id": nil},
			want:   []interface{}{uint(1), nil},
		},
		{
			name:   "composite key with no keys",
			fields: membershipSchema.PrimaryFields,
			value:  map[string]interface{}{},
			want:   []interface{}{nil, nil},
		},
		{
			name:   "typed map",
			fields: userSchema.PrimaryFields,
			value:  map[string]uint{"ID": 42},
			want:   []interface{}{uint(42)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dataResults, got := GetIdentityFieldValuesMap(context.Background(), reflect.ValueOf(tc.value), tc.fields)

			if len(got) != 1 || !reflect.DeepEqual(got[0], tc.want) {
				t.Errorf("identity values should be [%#v], but got %#v", tc.want, got)
			}

			if len(dataResults) != 1 {
				t.Errorf("should return exactly one data result, but got %#v", dataResults)
			}
		})
	}
}
