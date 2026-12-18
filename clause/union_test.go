package clause_test

import (
	"fmt"
	"testing"

	"gorm.io/gorm/clause"
)

func TestUnion(t *testing.T) {
	results := []struct {
		Clauses []clause.Interface
		Result  string
		Vars    []interface{}
	}{
		{
			[]clause.Interface{clause.Select{}, clause.From{}, clause.Union{
				Queries: []clause.UnionQuery{{Expression: clause.Expr{SQL: "SELECT * FROM `admins` WHERE `role` = ?", Vars: []interface{}{"admin"}}}},
			}},
			"SELECT * FROM `users` UNION SELECT * FROM `admins` WHERE `role` = ?",
			[]interface{}{"admin"},
		},
		{
			[]clause.Interface{clause.Select{}, clause.From{}, clause.Union{
				Queries: []clause.UnionQuery{{All: true, Expression: clause.Expr{SQL: "SELECT * FROM `admins`"}}},
			}, clause.Union{
				Queries: []clause.UnionQuery{{Expression: clause.Expr{SQL: "SELECT * FROM `guests` WHERE `age` > ?", Vars: []interface{}{18}}}},
			}},
			"SELECT * FROM `users` UNION ALL SELECT * FROM `admins` UNION SELECT * FROM `guests` WHERE `age` > ?",
			[]interface{}{18},
		},
		{
			[]clause.Interface{clause.Select{}, clause.From{}, clause.Union{
				Queries: []clause.UnionQuery{
					{Expression: nil},
					{All: true, Expression: clause.Expr{SQL: "SELECT * FROM `admins`"}},
				},
			}},
			"SELECT * FROM `users` UNION ALL SELECT * FROM `admins`",
			nil,
		},
	}

	for idx, result := range results {
		t.Run(fmt.Sprintf("case #%v", idx), func(t *testing.T) {
			checkBuildClauses(t, result.Clauses, result.Result, result.Vars)
		})
	}
}
