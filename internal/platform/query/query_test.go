package query_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/query"
)

var model = &query.Model{
	Table: `"public"."posts"`,
	Fields: map[string]query.Field{
		"id":        {Column: "id", Type: query.UUID},
		"title":     {Column: "title", Type: query.String},
		"published": {Column: "published", Type: query.Bool, Nullable: true},
		"authorId":  {Column: "author", Type: query.UUID, Nullable: true},
		"version":   {Column: "version", Type: query.Int},
		"createdAt": {Column: "created_at", Type: query.DateTime},
	},
}

const id = "0193b3a4-7c1e-7cc0-8000-000000000001"

func where(t *testing.T, raw string) (string, []any) {
	t.Helper()

	args := &query.Args{}
	sql, err := model.Where(raw, args)
	require.NoError(t, err)

	return sql, args.Values()
}

func TestWhere(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		sql  string
		args []any
	}{
		{"empty", "", "TRUE", nil},
		{"empty object", "{}", "TRUE", nil},
		{"shorthand", `{"published":true}`, `t."published" = $1::boolean`, []any{true}},
		{"null", `{"authorId":null}`, `t."author" IS NULL`, nil},
		{"equals", `{"title":{"equals":"Go"}}`, `t."title" = $1::text`, []any{"Go"}},
		{"insensitive equals", `{"title":{"equals":"Go","mode":"insensitive"}}`, `lower(t."title") = lower($1::text)`, []any{"Go"}},
		{"contains", `{"title":{"contains":"50%_\\"}}`, `t."title" LIKE $1::text`, []any{`%50\%\_\\%`}},
		{"insensitive", `{"title":{"startsWith":"go","mode":"insensitive"}}`, `t."title" ILIKE $1::text`, []any{"go%"}},
		{"endsWith", `{"title":{"endsWith":"go"}}`, `t."title" LIKE $1::text`, []any{"%go"}},
		{"in", `{"id":{"in":["` + id + `"]}}`, `t."id" = ANY($1::uuid[])`, []any{[]any{uuid.MustParse(id)}}},
		{"notIn", `{"version":{"notIn":[1,2]}}`, `t."version" <> ALL($1::integer[])`, []any{[]any{int32(1), int32(2)}}},
		{"range", `{"version":{"gte":1,"lt":3}}`, `(t."version" >= $1::integer AND t."version" < $2::integer)`, []any{int32(1), int32(3)}},
		{"date", `{"createdAt":{"gt":"2026-01-02T03:04:05.000Z"}}`, `t."created_at" > $1::timestamptz`, []any{time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}},
		{"not value", `{"title":{"not":"x"}}`, `t."title" <> $1::text`, []any{"x"}},
		{"not null", `{"authorId":{"not":null}}`, `t."author" IS NOT NULL`, nil},
		{"not filter", `{"title":{"not":{"contains":"x"}}}`, `NOT (t."title" LIKE $1::text)`, []any{"%x%"}},
		{"in insensitive", `{"title":{"in":["A","b"],"mode":"insensitive"}}`, `lower(t."title") = ANY(ARRAY(SELECT lower(value) FROM unnest($1::text[]) AS value))`, []any{[]any{"A", "b"}}},
		{"gt insensitive", `{"title":{"gt":"M","mode":"insensitive"}}`, `lower(t."title") > lower($1::text)`, []any{"M"}},
		{"not value insensitive", `{"title":{"not":"x","mode":"insensitive"}}`, `lower(t."title") <> lower($1::text)`, []any{"x"}},
		{"not filter insensitive", `{"title":{"not":{"contains":"x"},"mode":"insensitive"}}`, `NOT (t."title" ILIKE $1::text)`, []any{"%x%"}},
		{"and", `{"AND":[{"published":true},{"authorId":"` + id + `"}]}`, `((t."published" = $1::boolean) AND (t."author" = $2::uuid))`, []any{true, uuid.MustParse(id)}},
		{"and object", `{"AND":{"published":true}}`, `((t."published" = $1::boolean))`, []any{true}},
		{"or", `{"OR":[{"published":true},{"authorId":"` + id + `"}]}`, `((t."published" = $1::boolean) OR (t."author" = $2::uuid))`, []any{true, uuid.MustParse(id)}},
		{"empty and or", `{"AND":[],"OR":[]}`, `(TRUE AND FALSE)`, nil},
		{"not", `{"NOT":[{"published":true},{"version":1}]}`, `(NOT (t."published" = $1::boolean) AND NOT (t."version" = $2::integer))`, []any{true, int32(1)}},
		{"fields in key order", `{"title":"a","published":false}`, `(t."published" = $1::boolean AND t."title" = $2::text)`, []any{false, "a"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sql, args := where(t, test.raw)
			assert.Equal(t, test.sql, sql)
			assert.Equal(t, test.args, args)
		})
	}
}

func TestWhereErrors(t *testing.T) {
	deep := strings.Repeat(`{"AND":`, query.MaxDepth) + "{}" + strings.Repeat("}", query.MaxDepth)

	for raw, message := range map[string]string{
		"{":                                "The where argument is not valid JSON.",
		"{} {}":                            "The where argument is not valid JSON.",
		"{}}":                              "The where argument is not valid JSON.",
		"{}]":                              "The where argument is not valid JSON.",
		"[]":                               query.MsgInvalidWhere,
		`{"password":"x"}`:                 query.MsgInvalidQuery,
		`{"title":{"like":"x"}}`:           query.MsgInvalidQuery,
		`{"title":{"contains":1}}`:         query.MsgInvalidQuery,
		`{"title":{"mode":"other"}}`:       query.MsgInvalidQuery,
		`{"published":{"gt":true}}`:        query.MsgInvalidQuery,
		`{"version":1.5}`:                  query.MsgInvalidQuery,
		`{"version":3000000000}`:           query.MsgInvalidQuery,
		`{"version":{"in":1}}`:             query.MsgInvalidQuery,
		`{"version":{"in":["a"]}}`:         query.MsgInvalidQuery,
		`{"id":"not-a-uuid"}`:              query.MsgInvalidQuery,
		`{"createdAt":"yesterday"}`:        query.MsgInvalidQuery,
		`{"AND":"x"}`:                      query.MsgInvalidQuery,
		`{"OR":[1]}`:                       query.MsgInvalidQuery,
		`{"NOT":[{"nope":1}]}`:             query.MsgInvalidQuery,
		`{"title":{"not":{"contains":1}}}`: query.MsgInvalidQuery,
		`{"title":{"not":1}}`:              query.MsgInvalidQuery,
		`{"title":{"equals":1}}`:           query.MsgInvalidQuery,
		`{"title":{"lt":1}}`:               query.MsgInvalidQuery,
		`{"published":{"equals":"yes"}}`:   query.MsgInvalidQuery,
		deep:                               query.MsgInvalidQuery,
	} {
		_, err := model.Where(raw, &query.Args{})
		require.Error(t, err, raw)
		assert.True(t, query.IsError(err))
		assert.Equal(t, message, err.Error(), raw)
	}
}

func TestOrderBy(t *testing.T) {
	orders, err := model.OrderBy(`[{"createdAt":"desc"},{"title":"asc"}]`)
	require.NoError(t, err)
	require.Len(t, orders, 2)
	assert.Equal(t, `t."created_at" DESC`, orders[0].String())
	assert.Equal(t, `t."title" ASC`, orders[1].String())

	orders, err = model.OrderBy(`{"version":"asc"}`)
	require.NoError(t, err)
	assert.Len(t, orders, 1)

	orders, err = model.OrderBy(" ")
	require.NoError(t, err)
	assert.Empty(t, orders)

	for raw, message := range map[string]string{
		"[":                            "The orderBy argument is not valid JSON.",
		`"title"`:                      query.MsgInvalidOrderBy,
		`[1]`:                          query.MsgInvalidOrderBy,
		`[{"title":"asc","id":"asc"}]`: query.MsgInvalidQuery,
		`[{"password":"asc"}]`:         query.MsgInvalidQuery,
		`[{"title":"up"}]`:             query.MsgInvalidQuery,
	} {
		_, err := model.OrderBy(raw)
		require.Error(t, err, raw)
		assert.Equal(t, message, err.Error(), raw)
	}
}

func TestCursor(t *testing.T) {
	cursor := query.EncodeCursor(id)
	decoded, err := query.DecodeCursor(cursor)
	require.NoError(t, err)
	assert.Equal(t, id, decoded.String())

	// Padded cursors are read too
	decoded, err = query.DecodeCursor(base64.URLEncoding.EncodeToString([]byte(`{"id":"` + id + `"}`)))
	require.NoError(t, err)
	assert.Equal(t, id, decoded.String())

	for _, bad := range []string{"!!", base64.RawURLEncoding.EncodeToString([]byte("[]")), base64.RawURLEncoding.EncodeToString([]byte(`{"id":"x"}`))} {
		_, err := query.DecodeCursor(bad)
		require.Error(t, err)
		assert.Equal(t, query.MsgInvalidCursor, err.Error())
	}
}

func TestPage(t *testing.T) {
	statement, err := model.Page("t.*", query.PageRequest{Where: `{"published":true}`, OrderBy: `[{"createdAt":"desc"}]`, Size: 10}, `t."author" IS NOT NULL`)
	require.NoError(t, err)
	assert.Equal(t, `SELECT t.* FROM "public"."posts" AS t WHERE t."published" = $1::boolean AND t."author" IS NOT NULL ORDER BY t."created_at" DESC, t."id" ASC LIMIT $2`, statement.SQL)
	assert.Equal(t, []any{true, 11}, statement.Args)

	statement, err = model.Page("t.*", query.PageRequest{After: query.EncodeCursor(id), OrderBy: `[{"published":"asc"}]`})
	require.NoError(t, err)
	assert.Equal(t, `SELECT t.* FROM "public"."posts" AS t, (SELECT * FROM "public"."posts" WHERE "id" = $1) AS c WHERE TRUE AND (`+
		`(t."published" > c."published" OR (t."published" IS NULL AND c."published" IS NOT NULL)) OR `+
		`(t."published" IS NOT DISTINCT FROM c."published" AND t."id" > c."id")) ORDER BY t."published" ASC, t."id" ASC LIMIT $2`, statement.SQL)
	assert.Equal(t, query.DefaultPageSize, statement.Size)
	assert.True(t, statement.Forward)

	statement, err = model.Page("t.*", query.PageRequest{Before: query.EncodeCursor(id), OrderBy: `[{"published":"asc"},{"id":"desc"}]`, Size: 5000})
	require.NoError(t, err)
	assert.True(t, statement.Backward)
	assert.Equal(t, query.MaxPageSize, statement.Size)
	assert.Contains(t, statement.SQL, `(t."published" < c."published" OR (c."published" IS NULL AND t."published" IS NOT NULL)) OR (t."published" IS NOT DISTINCT FROM c."published" AND t."id" > c."id")`)
	assert.Contains(t, statement.SQL, `ORDER BY t."published" DESC, t."id" ASC`)

	for _, request := range []query.PageRequest{{Where: "["}, {OrderBy: "["}, {After: "bad"}} {
		_, err := model.Page("*", request)
		assert.Error(t, err)
	}
}

func TestPaginate(t *testing.T) {
	ids := []string{"a", "b", "c"}
	identity := func(s string) string { return s }

	page, info := query.Paginate(query.PageStatement{Size: 2}, append([]string{}, ids...), identity)
	assert.Equal(t, []string{"a", "b"}, page)
	assert.Equal(t, query.PageInfo{StartCursor: query.EncodeCursor("a"), EndCursor: query.EncodeCursor("b"), HasNextPage: true}, info)

	page, info = query.Paginate(query.PageStatement{Size: 5, Forward: true}, append([]string{}, ids...), identity)
	assert.Len(t, page, 3)
	assert.False(t, info.HasNextPage)
	assert.True(t, info.HasPreviousPage)

	// Backward pages come in reverse
	page, info = query.Paginate(query.PageStatement{Size: 2, Backward: true}, []string{"c", "b", "a"}, identity)
	assert.Equal(t, []string{"b", "c"}, page)
	assert.True(t, info.HasNextPage)
	assert.True(t, info.HasPreviousPage)

	page, info = query.Paginate(query.PageStatement{Size: 2}, []string{}, identity)
	assert.Empty(t, page)
	assert.Equal(t, query.PageInfo{}, info)
}

// Values are only ever bind parameters, and fields only the model's own columns: a filter cannot inject SQL.
func TestInjection(t *testing.T) {
	sql, args := where(t, `{"title":{"equals":"x'; DROP TABLE posts; --"}}`)
	assert.Equal(t, `t."title" = $1::text`, sql)
	assert.Equal(t, []any{"x'; DROP TABLE posts; --"}, args)

	for _, raw := range []string{
		`{"title\" = '' OR 1=1 --":{"equals":"x"}}`,
		`{"title":{"equals; DROP TABLE posts":"x"}}`,
		`{"version":{"equals":"1 OR 1=1"}}`,
		`{"id":{"equals":"1' OR '1'='1"}}`,
	} {
		_, err := model.Where(raw, &query.Args{})
		require.Error(t, err, raw)
		assert.True(t, query.IsError(err), raw)
	}
}
