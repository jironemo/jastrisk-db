package storage

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"jastrisk-dbms/internal/types"
	"os"

	"github.com/google/btree"
)

const SchemaHeaderSize = 512

// Table encapsulates a DB table's file, index, and schema.
type Table struct {
	Name   string
	File   *os.File
	Index  *btree.BTree
	Schema *types.Schema
}

// LoadTable loads a table from a .db file, starting records at SchemaHeaderSize offset.
func LoadTable(filePath string) (*Table, error) {
	f, err := os.OpenFile(filePath, os.O_RDWR, 0666)
	if err != nil {
		return nil, err
	}
	// Read schema from header
	schemaBuf := make([]byte, SchemaHeaderSize)
	if _, err := f.ReadAt(schemaBuf, 0); err != nil {
		f.Close()
		return nil, fmt.Errorf("failed to read schema header: %w", err)
	}
	buf := bytes.NewBuffer(schemaBuf)
	dec := gob.NewDecoder(buf)
	var schema types.Schema
	if err := dec.Decode(&schema); err != nil {
		f.Close()
		return nil, fmt.Errorf("failed to decode schema: %w", err)
	}
	// Build index
	index := btree.New(2)
	items, err := ReadAllRecords(f, &schema, SchemaHeaderSize)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("failed to read records: %w", err)
	}
	for _, item := range items {
		index.ReplaceOrInsert(item)
	}
	name := filePath
	return &Table{Name: name, File: f, Index: index, Schema: &schema}, nil
}
