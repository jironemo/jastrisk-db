package main

import (
	"bufio"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"jastrisk-dbms/internal/parser"
	"jastrisk-dbms/internal/storage"
)

// Table struct now lives in internal/storage/table.go

func logOp(msg string) {
	fmt.Printf("[LOG] %s\n", msg)
}

func loadTables(dbDir string) (map[string]*storage.Table, error) {
	tables := make(map[string]*storage.Table)
	files, err := filepath.Glob(filepath.Join(dbDir, "*.db"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		tbl, err := storage.LoadTable(file)
		if err != nil {
			logOp(fmt.Sprintf("Failed to load table from %s: %v", file, err))
			continue
		}
		name := strings.TrimSuffix(filepath.Base(file), ".db")
		tables[name] = tbl
		logOp(fmt.Sprintf("Loaded table '%s' from %s with %d rows", name, file, tbl.Index.Len()))
	}
	return tables, nil
}

func handleConn(conn net.Conn, tables map[string]*storage.Table) {
	defer func() {
		conn.Close()
		logOp(fmt.Sprintf("Client disconnected: %s", conn.RemoteAddr()))
	}()
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		input := scanner.Text()
		logOp(fmt.Sprintf("[QUERY] From %s: %s", conn.RemoteAddr(), input))

		start := time.Now()
		q, err := parser.ParseQuery(input)
		if err != nil {
			fmt.Fprintln(conn, "Query parse error:", err)
			fmt.Fprintln(conn, "END")
			logOp(fmt.Sprintf("Parse error: %v", err))
			continue
		}
		var opFunc func(interface{}) bool
		var val int32
		fmt.Sscanf(q.Value, "%d", &val)
		switch q.Operator {
		case ">":
			opFunc = func(v interface{}) bool { return v.(int32) > val }
		case "<":
			opFunc = func(v interface{}) bool { return v.(int32) < val }
		case ">=":
			opFunc = func(v interface{}) bool { return v.(int32) >= val }
		case "<=":
			opFunc = func(v interface{}) bool { return v.(int32) <= val }
		case "==":
			opFunc = func(v interface{}) bool { return v.(int32) == val }
		default:
			fmt.Fprintln(conn, "Unsupported operator")
			fmt.Fprintln(conn, "END")
			logOp("Unsupported operator: " + q.Operator)
			continue
		}
		table, ok := tables[q.Table]
		if !ok {
			fmt.Fprintln(conn, "Unknown table")
			fmt.Fprintln(conn, "END")
			logOp("Unknown table: " + q.Table)
			continue
		}
		results, err := storage.FilterRecordsByField(table.File, table.Index, table.Schema, q.Column, opFunc)
		if err != nil {
			fmt.Fprintln(conn, "Query execution error:", err)
			fmt.Fprintln(conn, "END")
			logOp(fmt.Sprintf("Query execution error: %v", err))
			continue
		}
		duration := time.Since(start)
		for _, r := range results {
			fmt.Fprintln(conn, r.Values)
		}
		fmt.Fprintf(conn, "META: rows=%d, time=%s\n", len(results), duration)
		fmt.Fprintln(conn, "END")
		logOp(fmt.Sprintf("Query on table '%s' returned %d rows in %s", q.Table, len(results), duration))
	}
}

func main() {
	dbDir := "." // current directory
	tables, err := loadTables(dbDir)
	if err != nil {
		logOp(fmt.Sprintf("Failed to load tables: %v", err))
		return
	}
	ln, err := net.Listen("tcp", ":9000")
	if err != nil {
		logOp(fmt.Sprintf("Listen error: %v", err))
		return
	}
	logOp("DBMS server listening on port 9000...")
	for {
		conn, err := ln.Accept()
		if err != nil {
			logOp(fmt.Sprintf("Connection error: %v", err))
			continue
		}
		logOp(fmt.Sprintf("New client connected: %s", conn.RemoteAddr()))
		go handleConn(conn, tables)
	}
}
