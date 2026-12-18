package clause

// UnionQuery represents a single query combined with UNION or UNION ALL.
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
	var written bool
	for _, query := range union.Queries {
		if query.Expression == nil {
			continue
		}

		if written {
			_ = builder.WriteByte(' ')
		}
		written = true

		_, _ = builder.WriteString("UNION ")
		if query.All {
			_, _ = builder.WriteString("ALL ")
		}
		query.Expression.Build(builder)
	}
}

// MergeClause merge union clauses
func (union Union) MergeClause(clause *Clause) {
	// The keyword is written per query because UNION and UNION ALL can be mixed.
	clause.Name = ""

	if v, ok := clause.Expression.(Union); ok {
		queries := make([]UnionQuery, 0, len(v.Queries)+len(union.Queries))
		queries = append(queries, v.Queries...)
		union.Queries = append(queries, union.Queries...)
	}

	clause.Expression = union
}
