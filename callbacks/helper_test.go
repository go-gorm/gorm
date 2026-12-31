package callbacks

import (
	"reflect"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

func TestLoadOrStoreVisitMap(t *testing.T) {
	var vm visitMap
	var loaded bool
	type testM struct {
		Name string
	}

	t1 := testM{Name: "t1"}
	t2 := testM{Name: "t2"}
	t3 := testM{Name: "t3"}

	vm = make(visitMap)
	if loaded = loadOrStoreVisitMap(&vm, reflect.ValueOf(&t1)); loaded {
		t.Fatalf("loaded should be false")
	}

	if loaded = loadOrStoreVisitMap(&vm, reflect.ValueOf(&t1)); !loaded {
		t.Fatalf("loaded should be true")
	}

	// t1 already exist but t2 not
	if loaded = loadOrStoreVisitMap(&vm, reflect.ValueOf([]*testM{&t1, &t2, &t3})); loaded {
		t.Fatalf("loaded should be false")
	}

	if loaded = loadOrStoreVisitMap(&vm, reflect.ValueOf([]*testM{&t2, &t3})); !loaded {
		t.Fatalf("loaded should be true")
	}
}

func TestConvertMapToValuesForCreate(t *testing.T) {
	testCase := []struct {
		name   string
		input  map[string]interface{}
		expect clause.Values
	}{
		{
			name: "Test convert string value",
			input: map[string]interface{}{
				"name": "my name",
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "name"}},
				Values:  [][]interface{}{{"my name"}},
			},
		},
		{
			name: "Test convert int value",
			input: map[string]interface{}{
				"age": 18,
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "age"}},
				Values:  [][]interface{}{{18}},
			},
		},
		{
			name: "Test convert float value",
			input: map[string]interface{}{
				"score": 99.5,
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "score"}},
				Values:  [][]interface{}{{99.5}},
			},
		},
		{
			name: "Test convert bool value",
			input: map[string]interface{}{
				"active": true,
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "active"}},
				Values:  [][]interface{}{{true}},
			},
		},
	}

	for _, tc := range testCase {
		t.Run(tc.name, func(t *testing.T) {
			actual := ConvertMapToValuesForCreate(&gorm.Statement{}, tc.input)
			if !reflect.DeepEqual(actual, tc.expect) {
				t.Errorf("expect %v got %v", tc.expect, actual)
			}
		})
	}
}

func TestConvertSliceOfMapToValuesForCreate(t *testing.T) {
	testCase := []struct {
		name   string
		input  []map[string]interface{}
		expect clause.Values
	}{
		{
			name: "Test convert slice of string value",
			input: []map[string]interface{}{
				{"name": "my name"},
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "name"}},
				Values:  [][]interface{}{{"my name"}},
			},
		},
		{
			name: "Test convert slice of int value",
			input: []map[string]interface{}{
				{"age": 18},
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "age"}},
				Values:  [][]interface{}{{18}},
			},
		},
		{
			name: "Test convert slice of float value",
			input: []map[string]interface{}{
				{"score": 99.5},
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "score"}},
				Values:  [][]interface{}{{99.5}},
			},
		},
		{
			name: "Test convert slice of bool value",
			input: []map[string]interface{}{
				{"active": true},
			},
			expect: clause.Values{
				Columns: []clause.Column{{Name: "active"}},
				Values:  [][]interface{}{{true}},
			},
		},
	}

	for _, tc := range testCase {
		t.Run(tc.name, func(t *testing.T) {
			actual := ConvertSliceOfMapToValuesForCreate(&gorm.Statement{}, tc.input)

			if !reflect.DeepEqual(actual, tc.expect) {
				t.Errorf("expected %v but got %v", tc.expect, actual)
			}
		})
	}
}

func TestHasReturning(t *testing.T) {
	type item struct {
		ID        string `gorm:"primaryKey"`
		Name      string
		ServerTag string `gorm:"->;default:'from-db'"`
		WriteOnly string `gorm:"->:false;<-:create"`
		Ignored   string `gorm:"-"`
	}

	s, err := schema.Parse(&item{}, schemaCache, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("parse schema error: %v", err)
	}

	testCases := []struct {
		name             string
		supportReturning bool
		schema           *schema.Schema
		returning        *clause.Returning
		wantOK           bool
		wantMode         gorm.ScanMode
	}{
		{
			name:             "unsupported dialector",
			supportReturning: false,
			schema:           s,
			returning:        &clause.Returning{},
			wantOK:           false,
			wantMode:         0,
		},
		{
			name:             "empty columns",
			supportReturning: true,
			schema:           s,
			returning:        &clause.Returning{},
			wantOK:           true,
			wantMode:         0,
		},
		{
			name:             "wildcard column",
			supportReturning: true,
			schema:           s,
			returning:        &clause.Returning{Columns: []clause.Column{{Name: "*"}}},
			wantOK:           true,
			wantMode:         0,
		},
		{
			name:             "table qualified wildcard column",
			supportReturning: true,
			schema:           s,
			returning:        &clause.Returning{Columns: []clause.Column{{Table: s.Table, Name: "*"}}},
			wantOK:           true,
			wantMode:         0,
		},
		{
			name:             "all readable columns",
			supportReturning: true,
			schema:           s,
			returning: &clause.Returning{Columns: []clause.Column{
				{Name: "id"},
				{Name: "name"},
				{Name: "server_tag"},
			}},
			wantOK:   true,
			wantMode: 0,
		},
		{
			name:             "partial columns",
			supportReturning: true,
			schema:           s,
			returning:        &clause.Returning{Columns: []clause.Column{{Name: "id"}, {Name: "server_tag"}}},
			wantOK:           true,
			wantMode:         gorm.ScanUpdate,
		},
		{
			name:             "duplicate columns do not satisfy all readable count",
			supportReturning: true,
			schema:           s,
			returning: &clause.Returning{Columns: []clause.Column{
				{Name: "id"},
				{Name: "id"},
				{Name: "name"},
			}},
			wantOK:   true,
			wantMode: gorm.ScanUpdate,
		},
		{
			name:             "aliased column does not match original field",
			supportReturning: true,
			schema:           s,
			returning: &clause.Returning{Columns: []clause.Column{
				{Name: "id"},
				{Name: "name", Alias: "display_name"},
				{Name: "server_tag"},
			}},
			wantOK:   true,
			wantMode: gorm.ScanUpdate,
		},
		{
			name:             "nil schema with explicit columns",
			supportReturning: true,
			schema:           nil,
			returning:        &clause.Returning{Columns: []clause.Column{{Name: "id"}}},
			wantOK:           true,
			wantMode:         gorm.ScanUpdate,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &gorm.DB{
				Statement: &gorm.Statement{
					Schema:  tc.schema,
					Clauses: map[string]clause.Clause{},
				},
			}
			if tc.schema != nil {
				tx.Statement.Table = tc.schema.Table
			}
			if tc.returning != nil {
				tx.Statement.Clauses["RETURNING"] = clause.Clause{
					Name:       "RETURNING",
					Expression: *tc.returning,
				}
			}

			gotOK, gotMode := hasReturning(tx, tc.supportReturning)
			if gotOK != tc.wantOK || gotMode != tc.wantMode {
				t.Fatalf("hasReturning() = (%v, %v), want (%v, %v)", gotOK, gotMode, tc.wantOK, tc.wantMode)
			}
		})
	}
}
