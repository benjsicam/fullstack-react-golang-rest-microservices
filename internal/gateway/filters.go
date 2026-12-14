package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	commonv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/common/v1"
)

// The where and orderBy inputs of the lists and counts mirror Prisma Client's: each model has its *WhereInput (AND,
// OR, NOT and a filter per field) and *OrderByInput. Clients send them as JSON in the query string; the gateway
// validates them against their schemas, and passes them to the microservices, which translate them to SQL.

// MaxJSONDepth is how deeply a where or orderBy may nest (each AND, OR, NOT and filter object is a level).
const MaxJSONDepth = 10

// MaxPageSize is the most records a page of a list holds.
const MaxPageSize = 100

// QueryMode is how a string filter compares: as it is, or case-insensitively.
type QueryMode string

// Schema names the QueryMode enum.
func (QueryMode) Schema(registry huma.Registry) *huma.Schema {
	return namedEnum(registry, "QueryMode", "", []any{"default", "insensitive"})
}

// SortOrder is the direction of a sort.
type SortOrder string

// Schema names the SortOrder enum.
func (SortOrder) Schema(registry huma.Registry) *huma.Schema {
	return namedEnum(registry, "SortOrder", "", []any{"asc", "desc"})
}

// NestedStringFilter is a filter of a string field, within a `not`.
type NestedStringFilter struct {
	Equals     *string             `json:"equals,omitempty"`
	In         *[]string           `json:"in,omitempty"`
	NotIn      *[]string           `json:"notIn,omitempty"`
	Lt         *string             `json:"lt,omitempty"`
	Lte        *string             `json:"lte,omitempty"`
	Gt         *string             `json:"gt,omitempty"`
	Gte        *string             `json:"gte,omitempty"`
	Contains   *string             `json:"contains,omitempty"`
	StartsWith *string             `json:"startsWith,omitempty"`
	EndsWith   *string             `json:"endsWith,omitempty"`
	Not        *NestedStringFilter `json:"not,omitempty"`
}

// StringFilter is a filter of a string field.
type StringFilter struct {
	Equals     *string             `json:"equals,omitempty"`
	In         *[]string           `json:"in,omitempty"`
	NotIn      *[]string           `json:"notIn,omitempty"`
	Lt         *string             `json:"lt,omitempty"`
	Lte        *string             `json:"lte,omitempty"`
	Gt         *string             `json:"gt,omitempty"`
	Gte        *string             `json:"gte,omitempty"`
	Contains   *string             `json:"contains,omitempty"`
	StartsWith *string             `json:"startsWith,omitempty"`
	EndsWith   *string             `json:"endsWith,omitempty"`
	Not        *NestedStringFilter `json:"not,omitempty"`
	Mode       *QueryMode          `json:"mode,omitempty"`
}

// UuidFilter is a filter of an id.
type UuidFilter struct { //nolint:revive // the schema's name
	Equals *string     `json:"equals,omitempty" format:"uuid"`
	In     *[]string   `json:"in,omitempty"`
	NotIn  *[]string   `json:"notIn,omitempty"`
	Not    *UuidFilter `json:"not,omitempty"`
}

// IntFilter is a filter of an integer field.
type IntFilter struct {
	Equals *int32     `json:"equals,omitempty"`
	In     *[]int32   `json:"in,omitempty"`
	NotIn  *[]int32   `json:"notIn,omitempty"`
	Lt     *int32     `json:"lt,omitempty"`
	Lte    *int32     `json:"lte,omitempty"`
	Gt     *int32     `json:"gt,omitempty"`
	Gte    *int32     `json:"gte,omitempty"`
	Not    *IntFilter `json:"not,omitempty"`
}

// BoolFilter is a filter of a boolean field.
type BoolFilter struct {
	Equals *bool       `json:"equals,omitempty"`
	Not    *BoolFilter `json:"not,omitempty"`
}

// DateTimeFilter is a filter of a date-time field.
type DateTimeFilter struct {
	Equals *string         `json:"equals,omitempty" format:"date-time"`
	In     *[]string       `json:"in,omitempty"`
	NotIn  *[]string       `json:"notIn,omitempty"`
	Lt     *string         `json:"lt,omitempty" format:"date-time"`
	Lte    *string         `json:"lte,omitempty" format:"date-time"`
	Gt     *string         `json:"gt,omitempty" format:"date-time"`
	Gte    *string         `json:"gte,omitempty" format:"date-time"`
	Not    *DateTimeFilter `json:"not,omitempty"`
}

// UserWhereInput is a filter of users.
type UserWhereInput struct {
	AND       *[]UserWhereInput `json:"AND,omitempty"`
	OR        *[]UserWhereInput `json:"OR,omitempty"`
	NOT       *[]UserWhereInput `json:"NOT,omitempty"`
	ID        *UuidFilter       `json:"id,omitempty"`
	Name      *StringFilter     `json:"name,omitempty"`
	Age       *IntFilter        `json:"age,omitempty"`
	CreatedAt *DateTimeFilter   `json:"createdAt,omitempty"`
	UpdatedAt *DateTimeFilter   `json:"updatedAt,omitempty"`
	Version   *IntFilter        `json:"version,omitempty"`
}

// UserOrderByInput is a sort of users.
type UserOrderByInput struct {
	ID        *SortOrder `json:"id,omitempty"`
	Name      *SortOrder `json:"name,omitempty"`
	Age       *SortOrder `json:"age,omitempty"`
	CreatedAt *SortOrder `json:"createdAt,omitempty"`
	UpdatedAt *SortOrder `json:"updatedAt,omitempty"`
	Version   *SortOrder `json:"version,omitempty"`
}

// PostWhereInput is a filter of posts.
type PostWhereInput struct {
	AND       *[]PostWhereInput `json:"AND,omitempty"`
	OR        *[]PostWhereInput `json:"OR,omitempty"`
	NOT       *[]PostWhereInput `json:"NOT,omitempty"`
	ID        *UuidFilter       `json:"id,omitempty"`
	Title     *StringFilter     `json:"title,omitempty"`
	Body      *StringFilter     `json:"body,omitempty"`
	Published *BoolFilter       `json:"published,omitempty"`
	AuthorID  *UuidFilter       `json:"authorId,omitempty"`
	CreatedAt *DateTimeFilter   `json:"createdAt,omitempty"`
	UpdatedAt *DateTimeFilter   `json:"updatedAt,omitempty"`
	Version   *IntFilter        `json:"version,omitempty"`
}

// PostOrderByInput is a sort of posts.
type PostOrderByInput struct {
	ID        *SortOrder `json:"id,omitempty"`
	Title     *SortOrder `json:"title,omitempty"`
	Body      *SortOrder `json:"body,omitempty"`
	Published *SortOrder `json:"published,omitempty"`
	AuthorID  *SortOrder `json:"authorId,omitempty"`
	CreatedAt *SortOrder `json:"createdAt,omitempty"`
	UpdatedAt *SortOrder `json:"updatedAt,omitempty"`
	Version   *SortOrder `json:"version,omitempty"`
}

// CommentWhereInput is a filter of comments.
type CommentWhereInput struct {
	AND       *[]CommentWhereInput `json:"AND,omitempty"`
	OR        *[]CommentWhereInput `json:"OR,omitempty"`
	NOT       *[]CommentWhereInput `json:"NOT,omitempty"`
	ID        *UuidFilter          `json:"id,omitempty"`
	Text      *StringFilter        `json:"text,omitempty"`
	AuthorID  *UuidFilter          `json:"authorId,omitempty"`
	PostID    *UuidFilter          `json:"postId,omitempty"`
	CreatedAt *DateTimeFilter      `json:"createdAt,omitempty"`
	UpdatedAt *DateTimeFilter      `json:"updatedAt,omitempty"`
	Version   *IntFilter           `json:"version,omitempty"`
}

// CommentOrderByInput is a sort of comments.
type CommentOrderByInput struct {
	ID        *SortOrder `json:"id,omitempty"`
	Text      *SortOrder `json:"text,omitempty"`
	AuthorID  *SortOrder `json:"authorId,omitempty"`
	PostID    *SortOrder `json:"postId,omitempty"`
	CreatedAt *SortOrder `json:"createdAt,omitempty"`
	UpdatedAt *SortOrder `json:"updatedAt,omitempty"`
	Version   *SortOrder `json:"version,omitempty"`
}

// Where is a parsed where input, in the services' terms: a JSON object.
type Where = map[string]any

// depth is how deeply a JSON value nests.
func depth(value any) int {
	deepest := 0

	switch value := value.(type) {
	case map[string]any:
		for _, item := range value {
			deepest = max(deepest, depth(item))
		}
	case []any:
		for _, item := range value {
			deepest = max(deepest, depth(item))
		}
	default:
		return 0
	}

	return deepest + 1
}

// parseJSONParam parses a JSON query string parameter and validates it against the schema of schemaType, as Huma
// validates a body.
func (g *Gateway) parseJSONParam(name, raw string, schemaType reflect.Type) (any, error) {
	if raw == "" {
		return nil, nil
	}

	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, &Error{StatusCode: 400, Code: CodeBadRequest, Message: Message{name + " must be a JSON value."}}
	}

	if depth(value) > MaxJSONDepth {
		return nil, &Error{StatusCode: 400, Code: CodeBadRequest, Message: Message{fmt.Sprintf("%s must not nest deeper than %d levels.", name, MaxJSONDepth)}}
	}

	registry := g.api.OpenAPI().Components.Schemas
	schema := registry.Schema(schemaType, true, "")
	result := &huma.ValidateResult{}

	huma.Validate(registry, schema, huma.NewPathBuffer([]byte(name), 0), huma.ModeWriteToServer, value, result)

	if len(result.Errors) > 0 {
		return nil, newHumaError(400, "validation failed", result.Errors...)
	}

	return value, nil
}

// parseWhere parses and validates a where input of type T.
func parseWhere[T any](g *Gateway, raw string) (Where, error) {
	value, err := g.parseJSONParam("where", raw, reflect.TypeFor[T]())
	if err != nil || value == nil {
		return nil, err
	}

	return value.(Where), nil
}

// parseOrderBy parses and validates an orderBy list of type T, and splits it into one field per object, in the
// order the client wrote them: [{"name":"asc","age":"desc"}] sorts by name, then age.
func parseOrderBy[T any](g *Gateway, raw string) (string, error) {
	value, err := g.parseJSONParam("orderBy", raw, reflect.TypeFor[[]T]())
	if err != nil || value == nil {
		return "", err
	}

	split, err := splitOrderBy(raw)
	if err != nil {
		return "", err
	}

	if len(split) == 0 {
		return "", nil
	}

	encoded, err := json.Marshal(split)

	return string(encoded), err
}

// splitOrderBy reads a list of objects, keeping the order of their keys.
func splitOrderBy(raw string) ([]map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))

	var result []map[string]any

	if _, err := decoder.Token(); err != nil { // [
		return nil, err
	}

	for decoder.More() {
		if _, err := decoder.Token(); err != nil { // {
			return nil, err
		}

		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}

			var direction any
			if err := decoder.Decode(&direction); err != nil {
				return nil, err
			}

			// null: not sorted on
			if direction != nil {
				result = append(result, map[string]any{key.(string): direction})
			}
		}

		if _, err := decoder.Token(); err != nil { // }
			return nil, err
		}
	}

	if _, err := decoder.Token(); err != nil && !errors.Is(err, io.EOF) { // ]
		return nil, err
	}

	return result, nil
}

// search is the filter behind the `q` parameter: a case-insensitive substring match on one field.
func search(field, q string) Where {
	if q == "" {
		return nil
	}

	return Where{field: Where{"contains": q, "mode": "insensitive"}}
}

// and combines where inputs, leaving out empty ones, and encodes the result for the microservices. Scoping that the
// gateway adds (such as the author in /me/posts) holds whatever the client's where says.
func and(conditions ...Where) string {
	present := make([]any, 0, len(conditions))

	for _, condition := range conditions {
		if len(condition) > 0 {
			present = append(present, condition)
		}
	}

	var where any

	switch len(present) {
	case 0:
		return ""
	case 1:
		where = present[0]
	default:
		where = Where{"AND": present}
	}

	encoded, _ := json.Marshal(where)

	return string(encoded)
}

// PageParams are the search and cursor pagination parameters of the lists.
type PageParams struct {
	Q      string `query:"q" doc:"A case-insensitive search of the main text field (name, title or text)"`
	First  int    `query:"first" minimum:"1" maximum:"100" doc:"The page size, after after (or from the start), between 1 and 100 (25 by default). Not with last or before: a page goes one way"`
	Last   int    `query:"last" minimum:"1" maximum:"100" doc:"The page size, before before (which it needs), between 1 and 100"`
	Before string `query:"before" doc:"The page before this cursor (a previous page's pageInfo.startCursor)"`
	After  string `query:"after" doc:"The page after this cursor (a previous page's pageInfo.endCursor)"`
}

// query is the page of a list's parameters, with its where and orderBy: first records (after after), or last records
// before before. Parameters of both directions together, or last without before, are refused rather than ignored.
func (p PageParams) query(where, orderBy string) (*commonv1.Query, error) {
	forward := p.First != 0 || p.After != ""
	backward := p.Last != 0 || p.Before != ""

	if (forward && backward) || (p.Last != 0 && p.Before == "") {
		return nil, userInputError(MsgPageArgsMixed)
	}

	q := &commonv1.Query{Where: where, OrderBy: orderBy}

	switch {
	case p.After != "":
		q.PageSize, q.After = int32(p.First), p.After //nolint:gosec // at most MaxPageSize
	case p.Before != "":
		q.PageSize, q.Before = int32(p.Last), p.Before //nolint:gosec // at most MaxPageSize
	default:
		q.PageSize = int32(p.First) //nolint:gosec // at most MaxPageSize
	}

	return q, nil
}

// SearchParams is the `q` parameter of the counts.
type SearchParams struct {
	Q string `query:"q" doc:"A case-insensitive search of the main text field (name, title or text)"`
}
