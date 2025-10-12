package types

// Field types supported
// You can expand this as needed

// FieldType is the type of a field in a schema
// Int32Type, StringType, etc.
type FieldType int

const (
	Int32Type FieldType = iota
	StringType
)

type Field struct {
	Name string
	Type FieldType
}

type Schema struct {
	Fields []Field
}

// A record is a slice of values, schema defines order and type
// You can add more metadata if needed
type Record struct {
	Values []interface{}
}
