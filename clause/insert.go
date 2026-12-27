package clause

type Insert struct {
	Table    Table
	Modifier string
}

// Name insert clause name
func (insert Insert) Name() string {
	return "INSERT"
}

// Build build insert clause
func (insert Insert) Build(builder Builder) {
	if insert.Modifier != "" {
		builder.WriteString(insert.Modifier)
		builder.WriteByte(' ')
	}

	builder.WriteString("INTO ")
	table := insert.Table
	if table.Name == "" {
		table.Name = CurrentTable
	}
	builder.WriteQuoted(table)
}

// MergeClause merge insert clause
func (insert Insert) MergeClause(clause *Clause) {
	if v, ok := clause.Expression.(Insert); ok {
		if insert.Modifier == "" {
			insert.Modifier = v.Modifier
		}
		if insert.Table.Name == "" {
			insert.Table.Name = v.Table.Name
			if insert.Table.Alias == "" {
				insert.Table.Alias = v.Table.Alias
			}
			if !insert.Table.Raw {
				insert.Table.Raw = v.Table.Raw
			}
		}
	}
	clause.Expression = insert
}
