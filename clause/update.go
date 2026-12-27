package clause

type Update struct {
	Modifier string
	Table    Table
}

// Name update clause name
func (update Update) Name() string {
	return "UPDATE"
}

// Build build update clause
func (update Update) Build(builder Builder) {
	if update.Modifier != "" {
		builder.WriteString(update.Modifier)
		builder.WriteByte(' ')
	}

	table := update.Table
	if table.Name == "" {
		table.Name = CurrentTable
	}
	builder.WriteQuoted(table)
}

// MergeClause merge update clause
func (update Update) MergeClause(clause *Clause) {
	if v, ok := clause.Expression.(Update); ok {
		if update.Modifier == "" {
			update.Modifier = v.Modifier
		}
		if update.Table.Name == "" {
			update.Table.Name = v.Table.Name
			if update.Table.Alias == "" {
				update.Table.Alias = v.Table.Alias
			}
			if !update.Table.Raw {
				update.Table.Raw = v.Table.Raw
			}
		}
	}
	clause.Expression = update
}
