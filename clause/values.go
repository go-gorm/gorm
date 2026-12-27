package clause

import "errors"

type Values struct {
	Columns []Column
	Values  [][]interface{}
}

// Name from clause name
func (Values) Name() string {
	return "VALUES"
}

// Build build from clause
func (values Values) Build(builder Builder) {
	if len(values.Columns) > 0 {
		if len(values.Values) == 0 {
			_ = builder.AddError(errors.New("insert columns specified without values"))
			return
		}

		_ = builder.WriteByte('(')
		for idx, column := range values.Columns {
			if idx > 0 {
				_ = builder.WriteByte(',')
			}
			builder.WriteQuoted(column)
		}
		_, _ = builder.WriteString(") ")
	} else if !values.hasValues() {
		_, _ = builder.WriteString("DEFAULT VALUES")
		return
	}

	_, _ = builder.WriteString("VALUES ")
	for idx, value := range values.Values {
		if idx > 0 {
			_ = builder.WriteByte(',')
		}

		_ = builder.WriteByte('(')
		builder.AddVar(builder, value...)
		_ = builder.WriteByte(')')
	}
}

// Inserts that rely entirely on database defaults can contain empty rows.
func (values Values) hasValues() bool {
	for _, row := range values.Values {
		if len(row) > 0 {
			return true
		}
	}
	return false
}

// MergeClause merge values clauses
func (values Values) MergeClause(clause *Clause) {
	clause.Name = ""
	clause.Expression = values
}
