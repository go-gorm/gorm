package clause_test

import (
	"fmt"
	"testing"

	"gorm.io/gorm/clause"
)

func TestUpdate(t *testing.T) {
	results := []struct {
		Clauses []clause.Interface
		Result  string
		Vars    []interface{}
	}{
		{
			[]clause.Interface{clause.Update{}},
			"UPDATE `users`", nil,
		},
		{
			[]clause.Interface{clause.Update{Modifier: "LOW_PRIORITY"}},
			"UPDATE LOW_PRIORITY `users`", nil,
		},
		{
			[]clause.Interface{clause.Update{Table: clause.Table{Name: "products"}, Modifier: "LOW_PRIORITY"}},
			"UPDATE LOW_PRIORITY `products`", nil,
		},
		{
			[]clause.Interface{clause.Update{Table: clause.Table{Alias: "u"}}},
			"UPDATE `users` `u`", nil,
		},
		{
			[]clause.Interface{clause.Update{Table: clause.Table{Raw: true}}},
			"UPDATE users", nil,
		},
		{
			[]clause.Interface{clause.Update{Table: clause.Table{Alias: "u", Raw: true}}},
			"UPDATE users u", nil,
		},
		{
			[]clause.Interface{
				clause.Update{Table: clause.Table{Name: "products"}},
				clause.Update{Table: clause.Table{Alias: "p"}},
			},
			"UPDATE `products` `p`", nil,
		},
		{
			[]clause.Interface{
				clause.Update{Table: clause.Table{Name: "products"}},
				clause.Update{Table: clause.Table{Raw: true}},
			},
			"UPDATE products", nil,
		},
		{
			[]clause.Interface{
				clause.Update{Table: clause.Table{Name: "products", Alias: "p", Raw: true}},
				clause.Update{Modifier: "LOW_PRIORITY"},
			},
			"UPDATE LOW_PRIORITY products p", nil,
		},
		{
			[]clause.Interface{
				clause.Update{Table: clause.Table{Name: "products", Alias: "p"}},
				clause.Update{Table: clause.Table{Alias: "q"}},
			},
			"UPDATE `products` `q`", nil,
		},
		{
			[]clause.Interface{
				clause.Update{Table: clause.Table{Name: "products", Alias: "p", Raw: true}},
				clause.Update{Table: clause.Table{Name: "orders"}},
			},
			"UPDATE `orders`", nil,
		},
	}

	for idx, result := range results {
		t.Run(fmt.Sprintf("case #%v", idx), func(t *testing.T) {
			checkBuildClauses(t, result.Clauses, result.Result, result.Vars)
		})
	}
}
