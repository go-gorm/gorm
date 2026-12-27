package clause_test

import (
	"fmt"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func TestValues(t *testing.T) {
	results := []struct {
		Clauses []clause.Interface
		Result  string
		Vars    []interface{}
	}{
		{
			[]clause.Interface{
				clause.Insert{},
				clause.Values{
					Columns: []clause.Column{{Name: "name"}, {Name: "age"}},
					Values:  [][]interface{}{{"jinzhu", 18}, {"josh", 1}},
				},
			},
			"INSERT INTO `users` (`name`,`age`) VALUES (?,?),(?,?)",
			[]interface{}{"jinzhu", 18, "josh", 1},
		},
		{
			[]clause.Interface{clause.Insert{}, clause.Values{
				Values: [][]interface{}{{"jinzhu", 18}, {"josh", 1}},
			}},
			"INSERT INTO `users` VALUES (?,?),(?,?)",
			[]interface{}{"jinzhu", 18, "josh", 1},
		},
		{
			[]clause.Interface{clause.Insert{}, clause.Values{}},
			"INSERT INTO `users` DEFAULT VALUES",
			nil,
		},
		{
			[]clause.Interface{clause.Insert{}, clause.Values{Values: [][]interface{}{{}}}},
			"INSERT INTO `users` DEFAULT VALUES",
			nil,
		},
	}

	for idx, result := range results {
		t.Run(fmt.Sprintf("case #%v", idx), func(t *testing.T) {
			checkBuildClauses(t, result.Clauses, result.Result, result.Vars)
		})
	}
}

func TestValuesColumnsWithoutRows(t *testing.T) {
	stmt := &gorm.Statement{DB: db.Session(&gorm.Session{})}
	values := clause.Values{Columns: []clause.Column{{Name: "name"}}}
	values.Build(stmt)
	if stmt.Error == nil {
		t.Fatalf("expected an error for columns without rows, got SQL %q", stmt.SQL.String())
	}
}
