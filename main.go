package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type table struct {
	columns []string
	rows    [][]string
}

type database struct {
	tables map[string]*table
}

func newDatabase() *database {
	return &database{tables: make(map[string]*table)}
}

func (db *database) exec(input string) (string, error) {
	stmt := strings.TrimSpace(input)
	stmt = strings.TrimSuffix(stmt, ";")
	stmt = strings.TrimSpace(stmt)
	if stmt == "" {
		return "", nil
	}

	lower := strings.ToLower(stmt)
	switch {
	case lower == ".tables":
		return db.listTables(), nil
	case strings.HasPrefix(lower, ".schema"):
		return db.schema(strings.TrimSpace(stmt[len(".schema"):]))
	case strings.HasPrefix(lower, "create table "):
		return db.createTable(stmt)
	case strings.HasPrefix(lower, "insert into "):
		return db.insertInto(stmt)
	case strings.HasPrefix(lower, "select "):
		return db.selectFrom(stmt)
	default:
		return "", fmt.Errorf("unsupported statement: %s", input)
	}
}

func (db *database) createTable(stmt string) (string, error) {
	const prefix = "create table "
	rest := strings.TrimSpace(stmt[len(prefix):])
	open := strings.Index(rest, "(")
	close := strings.LastIndex(rest, ")")
	if open <= 0 || close <= open {
		return "", errors.New("usage: create table table_name (col1, col2)")
	}

	name := normalizeName(rest[:open])
	if name == "" {
		return "", errors.New("table name is required")
	}
	if _, exists := db.tables[name]; exists {
		return "", fmt.Errorf("table %q already exists", name)
	}

	columns := splitCSV(rest[open+1 : close])
	if len(columns) == 0 {
		return "", errors.New("at least one column is required")
	}
	for i, col := range columns {
		columns[i] = normalizeName(col)
		if columns[i] == "" {
			return "", errors.New("column name cannot be empty")
		}
	}

	db.tables[name] = &table{columns: columns}
	return fmt.Sprintf("created table %s", name), nil
}

func (db *database) insertInto(stmt string) (string, error) {
	const prefix = "insert into "
	rest := strings.TrimSpace(stmt[len(prefix):])
	lowerRest := strings.ToLower(rest)
	valuesAt := strings.Index(lowerRest, " values ")
	if valuesAt <= 0 {
		return "", errors.New("usage: insert into table_name values (v1, v2)")
	}

	name := normalizeName(rest[:valuesAt])
	tbl, ok := db.tables[name]
	if !ok {
		return "", fmt.Errorf("table %q does not exist", name)
	}

	valuesPart := strings.TrimSpace(rest[valuesAt+len(" values "):])
	if !strings.HasPrefix(valuesPart, "(") || !strings.HasSuffix(valuesPart, ")") {
		return "", errors.New("values must be wrapped in parentheses")
	}

	values := splitCSV(valuesPart[1 : len(valuesPart)-1])
	if len(values) != len(tbl.columns) {
		return "", fmt.Errorf("got %d values, expected %d", len(values), len(tbl.columns))
	}
	for i, value := range values {
		values[i] = unquote(strings.TrimSpace(value))
	}

	tbl.rows = append(tbl.rows, values)
	return "inserted 1 row", nil
}

func (db *database) selectFrom(stmt string) (string, error) {
	const prefix = "select "
	rest := strings.TrimSpace(stmt[len(prefix):])
	lowerRest := strings.ToLower(rest)
	fromAt := strings.Index(lowerRest, " from ")
	if fromAt <= 0 {
		return "", errors.New("usage: select * from table_name")
	}

	fieldsPart := strings.TrimSpace(rest[:fromAt])
	name := normalizeName(rest[fromAt+len(" from "):])
	tbl, ok := db.tables[name]
	if !ok {
		return "", fmt.Errorf("table %q does not exist", name)
	}

	selected, err := selectedColumns(tbl.columns, fieldsPart)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	writeRow(&out, selected.names)
	for _, row := range tbl.rows {
		values := make([]string, 0, len(selected.indexes))
		for _, idx := range selected.indexes {
			values = append(values, row[idx])
		}
		writeRow(&out, values)
	}
	if len(tbl.rows) == 0 {
		out.WriteString("(empty)\n")
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

func (db *database) listTables() string {
	if len(db.tables) == 0 {
		return "(no tables)"
	}

	names := make([]string, 0, len(db.tables))
	for name := range db.tables {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "\n")
}

func (db *database) schema(name string) (string, error) {
	name = normalizeName(name)
	if name == "" {
		return "", errors.New("usage: .schema table_name")
	}
	tbl, ok := db.tables[name]
	if !ok {
		return "", fmt.Errorf("table %q does not exist", name)
	}
	return fmt.Sprintf("create table %s (%s)", name, strings.Join(tbl.columns, ", ")), nil
}

type columnSelection struct {
	names   []string
	indexes []int
}

func selectedColumns(columns []string, fieldsPart string) (columnSelection, error) {
	fieldsPart = strings.TrimSpace(fieldsPart)
	if fieldsPart == "*" {
		indexes := make([]int, len(columns))
		for i := range columns {
			indexes[i] = i
		}
		return columnSelection{names: columns, indexes: indexes}, nil
	}

	fields := splitCSV(fieldsPart)
	selection := columnSelection{
		names:   make([]string, 0, len(fields)),
		indexes: make([]int, 0, len(fields)),
	}
	for _, field := range fields {
		field = normalizeName(field)
		idx := indexOf(columns, field)
		if idx < 0 {
			return columnSelection{}, fmt.Errorf("unknown column %q", field)
		}
		selection.names = append(selection.names, columns[idx])
		selection.indexes = append(selection.indexes, idx)
	}
	return selection, nil
}

func runREPL(in io.Reader, out io.Writer) {
	db := newDatabase()
	scanner := bufio.NewScanner(in)

	fmt.Fprintln(out, "go-sql minimal database")
	fmt.Fprintln(out, "examples:")
	fmt.Fprintln(out, "  create table users (id, name);")
	fmt.Fprintln(out, "  insert into users values (1, 'Alice');")
	fmt.Fprintln(out, "  select * from users;")
	fmt.Fprintln(out, "type .tables, .schema table_name, exit, or quit")

	for {
		fmt.Fprint(out, "sql> ")
		if !scanner.Scan() {
			fmt.Fprintln(out)
			return
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "exit", "quit", ".exit", ".quit":
			return
		}

		result, err := db.exec(line)
		if err != nil {
			fmt.Fprintln(out, "error:", err)
			continue
		}
		if result != "" {
			fmt.Fprintln(out, result)
		}
	}
}

func splitCSV(input string) []string {
	var parts []string
	var current strings.Builder
	inQuote := false
	quote := rune(0)

	for _, r := range input {
		switch {
		case (r == '\'' || r == '"') && (!inQuote || r == quote):
			if inQuote {
				inQuote = false
				quote = 0
			} else {
				inQuote = true
				quote = r
			}
			current.WriteRune(r)
		case r == ',' && !inQuote:
			part := strings.TrimSpace(current.String())
			if part != "" {
				parts = append(parts, part)
			}
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}

	part := strings.TrimSpace(current.String())
	if part != "" {
		parts = append(parts, part)
	}
	return parts
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func unquote(value string) string {
	if len(value) < 2 {
		return value
	}
	if (value[0] == '\'' && value[len(value)-1] == '\'') ||
		(value[0] == '"' && value[len(value)-1] == '"') {
		return value[1 : len(value)-1]
	}
	return value
}

func writeRow(out *strings.Builder, values []string) {
	out.WriteString(strings.Join(values, " | "))
	out.WriteByte('\n')
}

func indexOf(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}
	return -1
}

func main() {
	runREPL(os.Stdin, os.Stdout)
}
