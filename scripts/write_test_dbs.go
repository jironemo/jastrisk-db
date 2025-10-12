package main

import (
	"bytes"
	"encoding/gob"
	"jastrisk-dbms/internal/storage"
	"jastrisk-dbms/internal/types"
	"os"

	"fmt"

	"github.com/google/btree"
)

func writeTestDB(filename string, schema *types.Schema, records []types.Record, idField int) error {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0666)
	if err != nil {
		return err
	}
	defer f.Close()
	// Write schema as header
	// Encode schema to buffer
	buf := new(bytes.Buffer)
	enc := gob.NewEncoder(buf)
	if err := enc.Encode(schema); err != nil {
		return err
	}
	// Pad buffer to 512 bytes
	schemaBytes := buf.Bytes()
	if len(schemaBytes) > 512 {
		return fmt.Errorf("Schema header too large (%d bytes)", len(schemaBytes))
	}
	pad := make([]byte, 512-len(schemaBytes))
	schemaBytes = append(schemaBytes, pad...)
	if _, err := f.Write(schemaBytes); err != nil {
		return err
	}
	fmt.Printf("[LOG] Wrote fixed 512-byte schema header for %s\n", filename)
	index := btree.New(2)
	for _, r := range records {
		if err := storage.WriteRecord(f, index, schema, r, idField); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	gob.Register(types.Schema{})
	gob.Register(types.Field{})
	gob.Register(types.Record{})

	userSchema := &types.Schema{
		Fields: []types.Field{
			{Name: "ID", Type: types.Int32Type},
			{Name: "Name", Type: types.StringType},
			{Name: "Age", Type: types.Int32Type},
		},
	}
	userRecords := []types.Record{
		{Values: []interface{}{int32(1), "Alice", int32(25)}},
		{Values: []interface{}{int32(2), "Bob", int32(30)}},
		{Values: []interface{}{int32(3), "Charlie", int32(35)}},
	}
	writeTestDB("users.db", userSchema, userRecords, 0)

	classSchema := &types.Schema{
		Fields: []types.Field{
			{Name: "ID", Type: types.Int32Type},
			{Name: "Title", Type: types.StringType},
			{Name: "Credits", Type: types.Int32Type},
		},
	}
	classRecords := []types.Record{
		{Values: []interface{}{int32(101), "Math", int32(3)}},
		{Values: []interface{}{int32(102), "History", int32(4)}},
		{Values: []interface{}{int32(103), "Biology", int32(2)}},
	}
	writeTestDB("classes.db", classSchema, classRecords, 0)
}
