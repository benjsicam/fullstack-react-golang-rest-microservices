package gateway

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	usersv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/users/v1"
)

type usersInput struct {
	PageParams

	Where   string `query:"where" doc:"A filter of the users, as JSON, e.g. {\"age\":{\"gte\":30}}. Combined with q using AND."`
	OrderBy string `query:"orderBy" doc:"The order of the users, as JSON, e.g. [{\"createdAt\":\"desc\"}]"`
}

type userCountInput struct {
	SearchParams

	Where string `query:"where" doc:"A filter of the users, as JSON, e.g. {\"age\":{\"gte\":30}}. Combined with q using AND."`
}

// IDParam is the id of the record in the path.
type IDParam struct {
	ID string `path:"id" format:"uuid"`
}

type usersPageOutput struct{ Body UsersPage }

type countOutput struct{ Body Count }

type publicUserOutput struct{ Body PublicUser }

func (g *Gateway) registerUsers() {
	tags := []string{"users"}

	register(g, huma.Operation{
		OperationID: "getUsers", Method: http.MethodGet, Path: "/users", Tags: tags, Security: signedIn,
		Summary: "List users", Description: "A page of users, searched by name with q.",
	}, []int{400, 401}, g.getUsers)

	register(g, huma.Operation{
		OperationID: "getUserCount", Method: http.MethodGet, Path: "/users/count", Tags: tags, Security: signedIn,
		Summary: "Count users",
	}, []int{400, 401}, g.getUserCount)

	register(g, huma.Operation{
		OperationID: "getUser", Method: http.MethodGet, Path: "/users/{id}", Tags: tags, Security: signedIn,
		Summary: "Get a user", Description: "Their public profile: an email is shown to its owner only, on GET /me.",
	}, []int{400, 401, 404}, g.getUser)
}

func (g *Gateway) getUsers(ctx context.Context, input *usersInput) (*usersPageOutput, error) {
	where, err := parseWhere[UserWhereInput](g, input.Where)
	if err != nil {
		return nil, err
	}

	orderBy, err := parseOrderBy[UserOrderByInput](g, input.OrderBy)
	if err != nil {
		return nil, err
	}

	query, err := input.query(and(search("name", input.Q), where), orderBy)
	if err != nil {
		return nil, err
	}

	response, err := g.clients.Users.ListUsers(ctx, &usersv1.ListUsersRequest{Query: query})
	if err != nil {
		return nil, err
	}

	page := UsersPage{Data: make([]PublicUser, len(response.GetEdges())), PageInfo: toPageInfo(response.GetPageInfo())}
	for i, edge := range response.GetEdges() {
		page.Data[i] = toPublicUser(edge.GetNode())
	}

	return &usersPageOutput{Body: page}, nil
}

func (g *Gateway) getUserCount(ctx context.Context, input *userCountInput) (*countOutput, error) {
	where, err := parseWhere[UserWhereInput](g, input.Where)
	if err != nil {
		return nil, err
	}

	response, err := g.clients.Users.CountUsers(ctx, &usersv1.CountUsersRequest{Where: and(search("name", input.Q), where)})
	if err != nil {
		return nil, err
	}

	return &countOutput{Body: Count{Count: response.GetCount()}}, nil
}

func (g *Gateway) getUser(ctx context.Context, input *IDParam) (*publicUserOutput, error) {
	response, err := g.clients.Users.GetUser(ctx, &usersv1.GetUserRequest{Id: input.ID})
	if err != nil {
		return nil, err
	}

	return &publicUserOutput{Body: toPublicUser(response.GetUser())}, nil
}
