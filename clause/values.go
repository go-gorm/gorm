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
			builder.AddError(errors.New("insert columns specified without values"))
			return
		}

		builder.WriteByte('(')
		for idx, column := range values.Columns {
			if idx > 0 {
				builder.WriteByte(',')
			}
			builder.WriteQuoted(column)
		}
		builder.WriteString(") ")
	} else if !values.hasValues() {
		builder.WriteString("DEFAULT VALUES")
		return
	}

	builder.WriteString("VALUES ")
	for idx, value := range values.Values {
		if idx > 0 {
			builder.WriteByte(',')
		}

		builder.WriteByte('(')
		builder.AddVar(builder, value...)
		builder.WriteByte(')')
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
