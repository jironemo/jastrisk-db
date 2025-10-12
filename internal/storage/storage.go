package storage

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"jastrisk-dbms/internal/types"
	"os"

	"github.com/google/btree"
)

// Read all records sequentially from a file, starting at offset, returning offsets for indexing
func ReadAllRecords(f *os.File, schema *types.Schema, startOffset int64) ([]IndexItem, error) {
	var items []IndexItem
	offset := startOffset
	for {
		// Try to read a record at current offset
		rec, err := ReadRecordAtOffset(f, schema, offset)
		if err != nil {
			if err == io.EOF {
				break
			}
			return items, err
		}
		// Assume first field is ID
		id := rec.Values[0].(int32)
		items = append(items, IndexItem{ID: id, Offset: offset})
		// Move offset to next record
		// Seek to offset, read record length, then skip record
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return items, err
		}
		var recLen int32
		if err := binary.Read(f, binary.LittleEndian, &recLen); err != nil {
			return items, err
		}
		offset += int64(4 + recLen)
	}
	return items, nil
}

type IndexItem struct {
	ID     int32
	Offset int64
}

func (a IndexItem) Less(b btree.Item) bool {
	return a.ID < b.(IndexItem).ID
}

// Write record and update index (uses schema)
func WriteRecord(f *os.File, index *btree.BTree, schema *types.Schema, r types.Record, idField int) error {
	offset, _ := f.Seek(0, io.SeekCurrent)
	buf := new(bytes.Buffer)
	start := buf.Len()
	binary.Write(buf, binary.LittleEndian, int32(0)) // placeholder for record length
	for i, field := range schema.Fields {
		switch field.Type {
		case types.Int32Type:
			binary.Write(buf, binary.LittleEndian, r.Values[i].(int32))
		case types.StringType:
			s := r.Values[i].(string)
			binary.Write(buf, binary.LittleEndian, int32(len(s)))
			buf.Write([]byte(s))
		}
	}
	data := buf.Bytes()
	recLen := int32(len(data) - 4)
	binary.LittleEndian.PutUint32(data[start:], uint32(recLen))
	_, err := f.Write(data)
	if err != nil {
		return err
	}
	// Use the idField as the key for the index
	id := r.Values[idField].(int32)
	index.ReplaceOrInsert(IndexItem{ID: id, Offset: offset})
	// Logging
	fmt.Printf("[LOG] WriteRecord: file=%s offset=%d id=%d values=%v\n", f.Name(), offset, id, r.Values)
	return nil
}

// Read record at specific offset (uses schema)
func ReadRecordAtOffset(f *os.File, schema *types.Schema, offset int64) (types.Record, error) {
	var rec types.Record
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return rec, err
	}
	var recLen int32
	if err := binary.Read(f, binary.LittleEndian, &recLen); err != nil {
		return rec, err
	}
	data := make([]byte, recLen)
	if _, err := f.Read(data); err != nil {
		return rec, err
	}
	buf := bytes.NewReader(data)
	rec.Values = make([]interface{}, len(schema.Fields))
	for i, field := range schema.Fields {
		switch field.Type {
		case types.Int32Type:
			var v int32
			binary.Read(buf, binary.LittleEndian, &v)
			rec.Values[i] = v
		case types.StringType:
			var l int32
			binary.Read(buf, binary.LittleEndian, &l)
			b := make([]byte, l)
			buf.Read(b)
			rec.Values[i] = string(b)
		}
	}
	return rec, nil
}

// Read record by ID using B-Tree index (uses schema)
func ReadSingleRecord(f *os.File, index *btree.BTree, schema *types.Schema, id int32) (types.Record, error) {
	item := index.Get(IndexItem{ID: id})
	if item == nil {
		return types.Record{}, io.EOF
	}
	offset := item.(IndexItem).Offset
	return ReadRecordAtOffset(f, schema, offset)
}

// Filter records by a predicate on a field (generalized)
func FilterRecordsByField(f *os.File, index *btree.BTree, schema *types.Schema, fieldName string, pred func(interface{}) bool) ([]types.Record, error) {
	var results []types.Record
	fieldIdx := -1
	for i, field := range schema.Fields {
		if field.Name == fieldName {
			fieldIdx = i
			break
		}
	}
	if fieldIdx == -1 {
		return nil, io.EOF
	}
	index.Ascend(func(item btree.Item) bool {
		idx := item.(IndexItem)
		rec, err := ReadRecordAtOffset(f, schema, idx.Offset)
		if err != nil {
			return false
		}
		if pred(rec.Values[fieldIdx]) {
			results = append(results, rec)
		}
		return true
	})
	return results, nil
}
