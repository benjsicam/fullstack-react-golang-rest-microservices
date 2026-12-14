package query

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// DefaultPageSize is the size of a page when the query does not say.
const DefaultPageSize = 25

// MaxPageSize is the largest page a query may ask for.
const MaxPageSize = 1000

// EncodeCursor is the opaque cursor of a record: its id.
func EncodeCursor(id string) string {
	raw, _ := json.Marshal(struct {
		ID string `json:"id"`
	}{ID: id})

	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeCursor is the id of a cursor, or an Error when it is not one.
func DecodeCursor(cursor string) (uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(cursor, "="))
	if err != nil {
		return uuid.UUID{}, invalid(MsgInvalidCursor)
	}

	var decoded struct {
		ID string `json:"id"`
	}

	if json.Unmarshal(raw, &decoded) != nil {
		return uuid.UUID{}, invalid(MsgInvalidCursor)
	}

	id, err := uuid.Parse(decoded.ID)
	if err != nil {
		return uuid.UUID{}, invalid(MsgInvalidCursor)
	}

	return id, nil
}

// PageRequest is a page of a list: its size, and the cursor it starts after or ends before.
type PageRequest struct {
	Where   string
	OrderBy string
	Size    int
	After   string
	Before  string
}

// PageStatement is the SELECT of a page: one record more than the page holds is asked for, to tell whether there is
// another page in the direction of travel. Backward pages come in reverse order.
type PageStatement struct {
	SQL      string
	Args     []any
	Size     int
	Backward bool
	Forward  bool
}

// PageInfo is where a page stands.
type PageInfo struct {
	StartCursor     string
	EndCursor       string
	HasNextPage     bool
	HasPreviousPage bool
}

// Page builds the statement of a page of records, selecting columns (of the table aliased Alias).
//
// Records are sorted by the orderBy fields and then by id, so the order is stable and a cursor (a record's id) is
// unique. A cursor compares the records with the cursor's own, in the sort order, as Prisma's cursors do: a cursor
// whose record no longer exists gives an empty page.
func (m *Model) Page(columns string, request PageRequest, scope ...string) (PageStatement, error) {
	args := &Args{}

	where, err := m.Where(request.Where, args)
	if err != nil {
		return PageStatement{}, err
	}

	orders, err := m.OrderBy(request.OrderBy)
	if err != nil {
		return PageStatement{}, err
	}

	id := m.Fields["id"]
	hasID := false

	for _, order := range orders {
		if order.Field.Column == id.Column {
			hasID = true
		}
	}

	if !hasID {
		orders = append(orders, Order{Field: id})
	}

	size := request.Size
	if size <= 0 {
		size = DefaultPageSize
	}

	size = min(size, MaxPageSize)

	statement := PageStatement{Size: size}
	conditions := append([]string{where}, scope...)
	from := m.Table + " AS " + Alias

	cursor := request.After
	if cursor == "" && request.Before != "" {
		cursor = request.Before
		statement.Backward = true
	}

	statement.Forward = request.After != ""

	if statement.Backward {
		for i := range orders {
			orders[i].Desc = !orders[i].Desc
		}
	}

	if cursor != "" {
		cursorID, err := DecodeCursor(cursor)
		if err != nil {
			return PageStatement{}, err
		}

		from += ", (SELECT * FROM " + m.Table + " WHERE " + quote(id.Column) + " = " + args.Add(cursorID) + ") AS c"
		conditions = append(conditions, after(orders))
	}

	sort := make([]string, 0, len(orders))
	for _, order := range orders {
		sort = append(sort, order.String())
	}

	statement.SQL = "SELECT " + columns + " FROM " + from + " WHERE " + strings.Join(conditions, " AND ") +
		" ORDER BY " + strings.Join(sort, ", ") + " LIMIT " + args.Add(size+1)
	statement.Args = args.Values()

	return statement, nil
}

// after is the condition of the records that come after the cursor's record (c) in this order. In PostgreSQL's
// default order, NULLs come last in ascending order and first in descending order.
func after(orders []Order) string {
	alternatives := make([]string, 0, len(orders))
	equal := make([]string, 0, len(orders))

	for _, order := range orders {
		record := col(order.Field)
		cursor := "c." + quote(order.Field.Column)

		var comes string

		switch {
		case !order.Field.Nullable && order.Desc:
			comes = record + " < " + cursor
		case !order.Field.Nullable:
			comes = record + " > " + cursor
		case order.Desc:
			comes = "(" + record + " < " + cursor + " OR (" + cursor + " IS NULL AND " + record + " IS NOT NULL))"
		default:
			comes = "(" + record + " > " + cursor + " OR (" + record + " IS NULL AND " + cursor + " IS NOT NULL))"
		}

		alternatives = append(alternatives, conjunction(append(append([]string{}, equal...), comes)))

		if order.Field.Nullable {
			equal = append(equal, record+" IS NOT DISTINCT FROM "+cursor)
		} else {
			equal = append(equal, record+" = "+cursor)
		}
	}

	return "(" + strings.Join(alternatives, " OR ") + ")"
}

// Paginate turns the rows a PageStatement returned (one more than the page, maybe) into the page and its PageInfo.
func Paginate[T any](statement PageStatement, rows []T, id func(T) string) ([]T, PageInfo) {
	more := len(rows) > statement.Size
	if more {
		rows = rows[:statement.Size]
	}

	info := PageInfo{}

	if statement.Backward {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}

		info.HasNextPage = true
		info.HasPreviousPage = more
	} else {
		info.HasNextPage = more
		info.HasPreviousPage = statement.Forward
	}

	if len(rows) > 0 {
		info.StartCursor = EncodeCursor(id(rows[0]))
		info.EndCursor = EncodeCursor(id(rows[len(rows)-1]))
	}

	return rows, info
}
