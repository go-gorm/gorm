package clause

// UnionQuery a query combined with UNION or UNION ALL
type UnionQuery struct {
	All        bool
	Expression Expression
}

// Union union clause
type Union struct {
	Queries []UnionQuery
}

// Name union clause name
func (Union) Name() string {
	return "UNION"
}

// Build build union clause
func (union Union) Build(builder Builder) {
	for idx, query := range union.Queries {
		if idx > 0 {
			_ = builder.WriteByte(' ')
		}

		_, _ = builder.WriteString("UNION ")
		if query.All {
			_, _ = builder.WriteString("ALL ")
		}
		query.Expression.Build(builder)
	}
}

// MergeClause merge union clauses
func (union Union) MergeClause(clause *Clause) {
	// the keyword is written per query, as UNION and UNION ALL can be mixed
	clause.Name = ""

	if v, ok := clause.Expression.(Union); ok {
		queries := make([]UnionQuery, 0, len(v.Queries)+len(union.Queries))
		queries = append(queries, v.Queries...)
		union.Queries = append(queries, union.Queries...)
	}

	clause.Expression = union
}
