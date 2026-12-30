package gorm

import (
	"reflect"
	"testing"

	"gorm.io/gorm/clause"
)

// Keep the interface dispatch as a reference for all built-in merge behavior.
func mergeThroughInterface(s *Statement, v clause.Interface) {
	if opt, ok := v.(StatementModifier); ok {
		opt.ModifyStatement(s)
		return
	}
	name := v.Name()
	c := s.Clauses[name]
	c.Name = name
	v.MergeClause(&c)
	s.Clauses[name] = c
}

type retainedClause struct {
	clause.Where
	retained *clause.Clause
}

func (c *retainedClause) MergeClause(dst *clause.Clause) {
	c.retained = dst
	c.Where.MergeClause(dst)
	dst.AfterExpression = clause.Expr{SQL: "after"}
}

type clauseModifier struct {
	clause.Where
	called bool
}

func (m *clauseModifier) ModifyStatement(*Statement) { m.called = true }

func TestAddQueryClauses(t *testing.T) {
	id := clause.Column{Name: "id"}
	name := clause.Column{Name: "name"}
	limit := 8
	clauses := []clause.Interface{
		clause.Select{Columns: []clause.Column{id, name}},
		clause.From{Tables: []clause.Table{{Name: "records"}}},
		clause.Where{Exprs: []clause.Expression{clause.Eq{Column: id, Value: 1}}},
		clause.Where{Exprs: []clause.Expression{clause.Neq{Column: name, Value: ""}}},
		clause.Limit{Limit: &limit},
		clause.Limit{Offset: 3},
		clause.OrderBy{Columns: []clause.OrderByColumn{{Column: id}}},
		clause.OrderBy{Columns: []clause.OrderByColumn{{Column: name, Desc: true}}},
		clause.OrderBy{Columns: []clause.OrderByColumn{{Column: id, Reorder: true}}},
		clause.GroupBy{Columns: []clause.Column{id}},
		clause.GroupBy{Columns: []clause.Column{name}},
		clause.Select{Distinct: true, Expression: clause.Expr{SQL: "?"}},
		&clause.Where{Exprs: []clause.Expression{clause.Gt{Column: id, Value: 2}}},
		clause.Locking{Strength: "UPDATE"},
	}
	a, b := new(Statement).clone(), new(Statement).clone()
	for i, c := range clauses {
		a.AddClause(c)
		mergeThroughInterface(b, c)
		if !reflect.DeepEqual(a.Clauses, b.Clauses) {
			t.Fatalf("clause %d (%T) differs", i, c)
		}
	}
	custom := &retainedClause{}
	a.AddClause(custom)
	if custom.retained == nil || a.Clauses["WHERE"].AfterExpression == nil {
		t.Fatal("missing custom merge")
	}
	custom.retained.Name = "changed"
	if a.Clauses["WHERE"].Name != "WHERE" {
		t.Fatal("stored clause aliases custom argument")
	}
	m := new(clauseModifier)
	a.AddClause(m)
	if !m.called {
		t.Fatal("statement modifier was bypassed")
	}
}

func BenchmarkAddQueryClauses(b *testing.B) {
	limit := 8
	id := clause.Column{Name: "id"}
	items := []clause.Interface{
		clause.Select{Columns: []clause.Column{id}},
		clause.From{},
		clause.Where{Exprs: []clause.Expression{clause.Eq{Column: id, Value: 1}}},
		clause.OrderBy{Columns: []clause.OrderByColumn{{Column: id}}},
		clause.Limit{Limit: &limit},
	}
	for _, tc := range []struct {
		name string
		add  func(*Statement, clause.Interface)
	}{
		{"interface", mergeThroughInterface},
		{"concrete", (*Statement).AddClause},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := new(Statement).clone()
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				for _, item := range items {
					tc.add(s, item)
				}
				if len(s.Clauses) != len(items) {
					b.Fatal("missing clauses")
				}
				for k := range s.Clauses {
					delete(s.Clauses, k)
				}
			}
		})
	}
}
