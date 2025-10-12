package parser

import (
	"fmt"
	"strings"
)

// Query represents a parsed query for db.Table(<table name>).find({column,op,value})
type Query struct {
	Table    string
	Column   string
	Operator string
	Value    string
}

// ParseQuery parses db.Table('users').find('Age','>',20)
func ParseQuery(query string) (*Query, error) {
	// Remove all leading/trailing whitespace and newlines, then all internal whitespace
	trimmed := strings.TrimSpace(query)
	trimmed = strings.ReplaceAll(trimmed, "\n", "")
	trimmed = strings.ReplaceAll(trimmed, "\r", "")
	// Remove trailing semicolon if present
	trimmed = strings.TrimSuffix(trimmed, ";")
	q := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	if !strings.HasPrefix(q, "db.Table(") {
		return nil, fmt.Errorf("query must start with db.Table(")
	}
	tableStart := len("db.Table(")
	tableEnd := strings.Index(q[tableStart:], ")")
	if tableEnd == -1 {
		return nil, fmt.Errorf("missing closing parenthesis for table name")
	}
	table := q[tableStart : tableStart+tableEnd]
	table = strings.Trim(table, "'\"")
	restStart := tableStart + tableEnd + 1
	rest := q[restStart:]
	if !strings.HasPrefix(rest, ".find(") || !strings.HasSuffix(rest, ")") {
		return nil, fmt.Errorf("missing .find(...)")
	}
	inner := rest[len(".find(") : len(rest)-1]
	// Tokenize: expect 'col','op',val (val may be quoted or not)
	tokens := []string{}
	curr := ""
	inQuote := false
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if c == '\'' || c == '"' {
			inQuote = !inQuote
			continue
		}
		if c == ',' && !inQuote {
			tokens = append(tokens, strings.TrimSpace(curr))
			curr = ""
			continue
		}
		curr += string(c)
	}
	if curr != "" {
		tokens = append(tokens, strings.TrimSpace(curr))
	}
	if len(tokens) != 3 {
		return nil, fmt.Errorf("find clause must have 3 tokens: column,op,value")
	}
	column := strings.Trim(tokens[0], "'\"")
	operator := strings.Trim(tokens[1], "'\"")
	value := strings.Trim(tokens[2], "'\"")
	return &Query{
		Table:    table,
		Column:   column,
		Operator: operator,
		Value:    value,
	}, nil
}
