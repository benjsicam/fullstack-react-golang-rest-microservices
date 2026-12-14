// Package query translates the where and orderBy inputs of the services' queries (JSON, in the shape of Prisma
// Client's inputs) to SQL, and pages through results with cursors.
//
// Only the fields of a Model can be filtered and sorted on, each with the filters of its type, and every value is a
// query parameter: the JSON never reaches the SQL text. Anything else is an Error, which the services answer with
// INVALID_ARGUMENT.
package query

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The messages of the errors of a query.
const (
	MsgInvalidQuery   = "Invalid query."
	MsgInvalidCursor  = "Invalid cursor."
	MsgInvalidWhere   = "The where argument must be an object."
	MsgInvalidOrderBy = "The orderBy argument must be an object or a list of objects."
	MsgWhereRequired  = "A where argument is required."
)

// MaxDepth is how deeply a where input may nest (each AND, OR, NOT and filter object is a level).
const MaxDepth = 32

// Error is a query that cannot run: the caller's mistake.
type Error struct {
	Message string
}

func (e *Error) Error() string { return e.Message }

func invalid(message string) error { return &Error{Message: message} }

// IsError is whether err is a query's Error.
func IsError(err error) bool {
	var target *Error

	return errors.As(err, &target)
}

// Type is the type of a field, which tells the filters it takes.
type Type int

const (
	String Type = iota
	UUID
	Int
	Bool
	DateTime
)

// sqlType is the type that parameters of a field are cast to.
func (t Type) sqlType() string {
	switch t {
	case UUID:
		return "uuid"
	case Int:
		return "integer"
	case Bool:
		return "boolean"
	case DateTime:
		return "timestamptz"
	default:
		return "text"
	}
}

// Field is a field that can be filtered and sorted on.
type Field struct {
	// Column is the column's name in the table.
	Column string
	Type   Type
	// Nullable is whether the column can be NULL, which changes how cursors compare it.
	Nullable bool
}

// Model is a table and the fields of it that queries may use, by their API names.
type Model struct {
	// Table is the table's quoted (and schema-qualified) name.
	Table string
	// Fields are the fields, by the name queries use (the API's, such as authorId).
	Fields map[string]Field
}

// Alias is the name the queries give the model's table.
const Alias = "t"

// Args collects the parameters of a statement.
type Args struct {
	values []any
}

// Add appends a parameter and returns its placeholder.
func (a *Args) Add(value any) string {
	a.values = append(a.values, value)

	return "$" + strconv.Itoa(len(a.values))
}

// Values are the parameters, in placeholder order.
func (a *Args) Values() []any { return a.values }

// decode parses JSON with numbers kept as json.Number, so that integers are told from other numbers.
func decode(raw string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	// More is false before a stray closing bracket too: only the end of the input will do
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}

	return nil
}

// ParseWhere parses a JSON-encoded where input: nil when it is empty.
func ParseWhere(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	var value any
	if err := decode(raw, &value); err != nil {
		return nil, invalid("The where argument is not valid JSON.")
	}

	where, ok := value.(map[string]any)
	if !ok {
		return nil, invalid(MsgInvalidWhere)
	}

	return where, nil
}

// col is a column of the model's table in a query.
func col(field Field) string { return Alias + "." + quote(field.Column) }

func quote(identifier string) string {
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

// Where is the SQL condition of a JSON-encoded where input ("TRUE" when it is empty), with its parameters added to
// args.
func (m *Model) Where(raw string, args *Args) (string, error) {
	where, err := ParseWhere(raw)
	if err != nil {
		return "", err
	}

	return m.Condition(where, args)
}

// Condition is the SQL condition of a parsed where input.
func (m *Model) Condition(where map[string]any, args *Args) (string, error) {
	return m.object(where, args, 1)
}

func (m *Model) object(where map[string]any, args *Args, depth int) (string, error) {
	if depth > MaxDepth {
		return "", invalid(MsgInvalidQuery)
	}

	clauses := make([]string, 0, len(where))

	// In a stable order, so that the same input is the same statement (and the same prepared statement)
	for _, key := range sortedKeys(where) {
		value := where[key]

		var (
			clause string
			err    error
		)

		switch key {
		case "AND":
			clause, err = m.logical(value, args, depth, " AND ", "TRUE")
		case "OR":
			clause, err = m.logical(value, args, depth, " OR ", "FALSE")
		case "NOT":
			// Every condition must be false
			clause, err = m.not(value, args, depth)
		default:
			field, ok := m.Fields[key]
			if !ok {
				return "", invalid(MsgInvalidQuery)
			}

			clause, err = filter(field, value, args, depth+1)
		}

		if err != nil {
			return "", err
		}

		clauses = append(clauses, clause)
	}

	return conjunction(clauses), nil
}

// conditions are the where inputs of AND, OR or NOT: one object, or a list of them.
func conditions(value any) ([]map[string]any, error) {
	switch value := value.(type) {
	case map[string]any:
		return []map[string]any{value}, nil
	case []any:
		list := make([]map[string]any, 0, len(value))

		for _, item := range value {
			object, ok := item.(map[string]any)
			if !ok {
				return nil, invalid(MsgInvalidQuery)
			}

			list = append(list, object)
		}

		return list, nil
	default:
		return nil, invalid(MsgInvalidQuery)
	}
}

func (m *Model) logical(value any, args *Args, depth int, operator, empty string) (string, error) {
	list, err := conditions(value)
	if err != nil {
		return "", err
	}

	if len(list) == 0 {
		return empty, nil
	}

	parts := make([]string, 0, len(list))

	for _, item := range list {
		part, err := m.object(item, args, depth+1)
		if err != nil {
			return "", err
		}

		parts = append(parts, "("+part+")")
	}

	return "(" + strings.Join(parts, operator) + ")", nil
}

func (m *Model) not(value any, args *Args, depth int) (string, error) {
	list, err := conditions(value)
	if err != nil {
		return "", err
	}

	parts := make([]string, 0, len(list))

	for _, item := range list {
		part, err := m.object(item, args, depth+1)
		if err != nil {
			return "", err
		}

		parts = append(parts, "NOT ("+part+")")
	}

	return conjunction(parts), nil
}

func conjunction(clauses []string) string {
	switch len(clauses) {
	case 0:
		return "TRUE"
	case 1:
		return clauses[0]
	default:
		return "(" + strings.Join(clauses, " AND ") + ")"
	}
}

// operators are the filters that each type takes.
var operators = map[Type]map[string]bool{
	String:   set("equals", "in", "notIn", "lt", "lte", "gt", "gte", "contains", "startsWith", "endsWith", "mode", "not"),
	UUID:     set("equals", "in", "notIn", "lt", "lte", "gt", "gte", "not"),
	Int:      set("equals", "in", "notIn", "lt", "lte", "gt", "gte", "not"),
	DateTime: set("equals", "in", "notIn", "lt", "lte", "gt", "gte", "not"),
	Bool:     set("equals", "not"),
}

var comparisons = map[string]string{"lt": "<", "lte": "<=", "gt": ">", "gte": ">="}

func set(values ...string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}

	return result
}

// filter is the condition on one field: a filter object, or a value (equals), or null (IS NULL).
func filter(field Field, value any, args *Args, depth int) (string, error) {
	if depth > MaxDepth {
		return "", invalid(MsgInvalidQuery)
	}

	object, ok := value.(map[string]any)
	if !ok {
		return equals(field, value, args, false)
	}

	insensitive := false

	if mode, ok := object["mode"]; ok {
		switch mode {
		case "insensitive":
			insensitive = true
		case "default":
		default:
			return "", invalid(MsgInvalidQuery)
		}
	}

	clauses := make([]string, 0, len(object))

	for _, operator := range sortedKeys(object) {
		if !operators[field.Type][operator] {
			return "", invalid(MsgInvalidQuery)
		}

		operand := object[operator]

		var (
			clause string
			err    error
		)

		switch operator {
		case "mode":
			continue
		case "equals":
			clause, err = equals(field, operand, args, insensitive)
		case "in", "notIn":
			clause, err = in(field, operand, args, operator == "notIn", insensitive)
		case "lt", "lte", "gt", "gte":
			var param string

			if param, err = parameter(field, operand, args); err == nil {
				clause = col(field) + " " + comparisons[operator] + " " + param
				if insensitive {
					clause = "lower(" + col(field) + ") " + comparisons[operator] + " lower(" + param + ")"
				}
			}
		case "contains", "startsWith", "endsWith":
			clause, err = like(field, operator, operand, args, insensitive)
		case "not":
			switch nested, ok := operand.(map[string]any); {
			case ok:
				// The mode of the filter holds inside its not, unless the not sets its own
				if _, set := nested["mode"]; insensitive && !set {
					nested = maps.Clone(nested)
					nested["mode"] = "insensitive"
				}

				clause, err = filter(field, nested, args, depth+1)
				clause = "NOT (" + clause + ")"
			case operand == nil:
				clause = col(field) + " IS NOT NULL"
			default:
				var param string

				if param, err = parameter(field, operand, args); err == nil {
					clause = col(field) + " <> " + param
					if insensitive {
						clause = "lower(" + col(field) + ") <> lower(" + param + ")"
					}
				}
			}
		}

		if err != nil {
			return "", err
		}

		clauses = append(clauses, clause)
	}

	return conjunction(clauses), nil
}

func equals(field Field, value any, args *Args, insensitive bool) (string, error) {
	if value == nil {
		return col(field) + " IS NULL", nil
	}

	param, err := parameter(field, value, args)
	if err != nil {
		return "", err
	}

	if insensitive {
		return "lower(" + col(field) + ") = lower(" + param + ")", nil
	}

	return col(field) + " = " + param, nil
}

func in(field Field, value any, args *Args, negate, insensitive bool) (string, error) {
	list, ok := value.([]any)
	if !ok {
		return "", invalid(MsgInvalidQuery)
	}

	values := make([]any, 0, len(list))

	for _, item := range list {
		converted, err := convert(field.Type, item)
		if err != nil {
			return "", err
		}

		values = append(values, converted)
	}

	param := args.Add(values) + "::" + field.Type.sqlType() + "[]"
	column := col(field)

	// mode is for String fields only: the column and each value in lower case
	if insensitive {
		column = "lower(" + column + ")"
		param = "ARRAY(SELECT lower(value) FROM unnest(" + param + ") AS value)"
	}

	if negate {
		return column + " <> ALL(" + param + ")", nil
	}

	return column + " = ANY(" + param + ")", nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func like(field Field, operator string, value any, args *Args, insensitive bool) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", invalid(MsgInvalidQuery)
	}

	pattern := likeEscaper.Replace(text)

	switch operator {
	case "contains":
		pattern = "%" + pattern + "%"
	case "startsWith":
		pattern += "%"
	default:
		pattern = "%" + pattern
	}

	keyword := " LIKE "
	if insensitive {
		keyword = " ILIKE "
	}

	return col(field) + keyword + args.Add(pattern) + "::text", nil
}

// parameter adds a value of the field's type to args, and returns its placeholder, cast to the field's type.
func parameter(field Field, value any, args *Args) (string, error) {
	converted, err := convert(field.Type, value)
	if err != nil {
		return "", err
	}

	return args.Add(converted) + "::" + field.Type.sqlType(), nil
}

// sortedKeys are the keys of an object in order.
func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}

// Order is one field to sort by.
type Order struct {
	Field Field
	Desc  bool
}

// OrderBy parses a JSON-encoded orderBy input: a {"field":"asc"|"desc"} object, or a list of them, one field each.
func (m *Model) OrderBy(raw string) ([]Order, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	var value any
	if err := decode(raw, &value); err != nil {
		return nil, invalid("The orderBy argument is not valid JSON.")
	}

	var list []any

	switch value := value.(type) {
	case []any:
		list = value
	case map[string]any:
		list = []any{value}
	default:
		return nil, invalid(MsgInvalidOrderBy)
	}

	orders := make([]Order, 0, len(list))

	for _, item := range list {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, invalid(MsgInvalidOrderBy)
		}

		// One field per object, as in Prisma: the order of an object's keys is not the order of the sort
		if len(object) != 1 {
			return nil, invalid(MsgInvalidQuery)
		}

		for name, direction := range object {
			field, ok := m.Fields[name]
			if !ok {
				return nil, invalid(MsgInvalidQuery)
			}

			switch direction {
			case "asc":
				orders = append(orders, Order{Field: field})
			case "desc":
				orders = append(orders, Order{Field: field, Desc: true})
			default:
				return nil, invalid(MsgInvalidQuery)
			}
		}
	}

	return orders, nil
}

// String is the condition for debugging and tests.
func (o Order) String() string {
	if o.Desc {
		return col(o.Field) + " DESC"
	}

	return col(o.Field) + " ASC"
}
