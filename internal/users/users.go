// Package users is the users microservice: the accounts of the blog and their credentials, in PostgreSQL, with a
// read cache of accounts by id in Redis.
package users

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	usersv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/users/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/entitycache"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/postgres"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/query"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/rpcerr"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/store"
)

// Name is the service's name.
const Name = "users-svc"

// model is the users table, and what queries may filter and sort on. The email and the password hash are not among
// them, but for the lookups the service itself needs (FindUser and CountUsers by email, for sign-in and signup): the
// gateway's API never lets clients filter on them.
func model(schema string) *query.Model {
	return &query.Model{
		Table: postgres.Table(schema, "users"),
		Fields: map[string]query.Field{
			"id":        {Column: "id", Type: query.UUID},
			"name":      {Column: "name", Type: query.String, Nullable: true},
			"email":     {Column: "email", Type: query.String, Nullable: true},
			"age":       {Column: "age", Type: query.Int, Nullable: true},
			"createdAt": {Column: "created_at", Type: query.DateTime},
			"updatedAt": {Column: "updated_at", Type: query.DateTime},
			"version":   {Column: "version", Type: query.Int},
		},
	}
}

// columns are the columns of a user, without the password hash, which is never cached nor listed.
var columns = []string{"id", "name", "email", "age", "created_at", "updated_at", "version"}

// secretColumns are the columns of a user with the password hash, which FindUser reads from the database.
var secretColumns = append(append([]string{}, columns...), "password")

type row struct {
	ID        uuid.UUID
	Name      *string
	Email     *string
	Age       *int32
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int32
}

func (r row) user() *usersv1.User {
	return &usersv1.User{
		Id:         r.ID.String(),
		Name:       deref(r.Name),
		Email:      deref(r.Email),
		Age:        r.Age,
		CreateTime: timestamppb.New(r.CreatedAt),
		UpdateTime: timestamppb.New(r.UpdatedAt),
		Version:    r.Version,
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func scan(collectable pgx.CollectableRow) (*usersv1.User, error) {
	var r row

	err := collectable.Scan(&r.ID, &r.Name, &r.Email, &r.Age, &r.CreatedAt, &r.UpdatedAt, &r.Version)

	return r.user(), err
}

func scanSecret(collectable pgx.CollectableRow) (*usersv1.User, error) {
	var (
		r        row
		password *string
	)

	err := collectable.Scan(&r.ID, &r.Name, &r.Email, &r.Age, &r.CreatedAt, &r.UpdatedAt, &r.Version, &password)
	user := r.user()
	user.PasswordHash = deref(password)

	return user, err
}

// codec is how users are cached: as protobuf JSON, without the password hash.
var codec = entitycache.Codec[*usersv1.User]{
	Marshal: func(user *usersv1.User) ([]byte, error) { return protojson.Marshal(user) },
	Unmarshal: func(raw []byte) (*usersv1.User, error) {
		user := &usersv1.User{}

		return user, protojson.Unmarshal(raw, user)
	},
	ID: (*usersv1.User).GetId,
}

// Server is the UserService.
type Server struct {
	usersv1.UnimplementedUserServiceServer

	table *store.Table[*usersv1.User]
}

// NewServer is the UserService over a database and its cache.
func NewServer(database service.Database) *Server {
	model := model(database.Schema)

	return &Server{table: &store.Table[*usersv1.User]{
		DB:      database.Pool,
		Model:   model,
		Columns: columns,
		Scan:    scan,
		ID:      (*usersv1.User).GetId,
		Cache:   entitycache.New(database.Redis, Name, "user", database.Cache.TTLDuration(), codec, database.Logger),
	}}
}

// ListUsers is a page of users.
func (s *Server) ListUsers(ctx context.Context, request *usersv1.ListUsersRequest) (*usersv1.ListUsersResponse, error) {
	q := request.GetQuery()

	users, info, err := s.table.List(ctx, query.PageRequest{Where: q.GetWhere(), OrderBy: q.GetOrderBy(), Size: int(q.GetPageSize()), After: q.GetAfter(), Before: q.GetBefore()})
	if err != nil {
		return nil, err
	}

	edges := make([]*usersv1.UserEdge, len(users))
	for i, user := range users {
		edges[i] = &usersv1.UserEdge{Node: user, Cursor: query.EncodeCursor(user.GetId())}
	}

	return &usersv1.ListUsersResponse{Edges: edges, PageInfo: service.PageInfo(info)}, nil
}

// GetUser is a user, from the cache when it holds it.
func (s *Server) GetUser(ctx context.Context, request *usersv1.GetUserRequest) (*usersv1.GetUserResponse, error) {
	user, ok, err := s.table.Get(ctx, request.GetId())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, rpcerr.NotFound()
	}

	return &usersv1.GetUserResponse{User: user}, nil
}

// BatchGetUsers are the users of these ids that exist.
func (s *Server) BatchGetUsers(ctx context.Context, request *usersv1.BatchGetUsersRequest) (*usersv1.BatchGetUsersResponse, error) {
	if err := service.CheckBatchSize(len(request.GetIds())); err != nil {
		return nil, err
	}

	users, err := s.table.GetMany(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}

	return &usersv1.BatchGetUsersResponse{Users: users}, nil
}

// FindUser is the first user a filter matches, with the password hash, from the database.
func (s *Server) FindUser(ctx context.Context, request *usersv1.FindUserRequest) (*usersv1.FindUserResponse, error) {
	user, ok, err := store.First(ctx, s.table.DB, s.table.Model, secretColumns, scanSecret, request.GetWhere())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, rpcerr.NotFound()
	}

	return &usersv1.FindUserResponse{User: user}, nil
}

// CountUsers is how many users a filter matches.
func (s *Server) CountUsers(ctx context.Context, request *usersv1.CountUsersRequest) (*usersv1.CountUsersResponse, error) {
	count, err := s.table.Count(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &usersv1.CountUsersResponse{Count: count}, nil
}

// CreateUser creates an account: ALREADY_EXISTS when the email has one.
func (s *Server) CreateUser(ctx context.Context, request *usersv1.CreateUserRequest) (*usersv1.CreateUserResponse, error) {
	user, err := s.table.Insert(ctx,
		store.Value{Column: "name", Value: request.GetName()},
		store.Value{Column: "email", Value: request.GetEmail()},
		store.Value{Column: "password", Value: request.GetPasswordHash()},
		store.Value{Column: "age", Value: request.Age},
	)
	if err != nil {
		return nil, err
	}

	return &usersv1.CreateUserResponse{User: user}, nil
}

// UpdateUser changes the fields of the update mask.
func (s *Server) UpdateUser(ctx context.Context, request *usersv1.UpdateUserRequest) (*usersv1.UpdateUserResponse, error) {
	data := request.GetUser()

	values, err := service.MaskValues(request.GetUpdateMask(), map[string]store.Value{
		"name":          {Column: "name", Value: data.GetName()},
		"email":         {Column: "email", Value: data.GetEmail()},
		"password_hash": {Column: "password", Value: data.GetPasswordHash()},
		"age":           {Column: "age", Value: data.Age},
	})
	if err != nil {
		return nil, err
	}

	user, err := s.table.Update(ctx, data.GetId(), values...)
	if err != nil {
		return nil, err
	}

	return &usersv1.UpdateUserResponse{User: user}, nil
}

// DeleteUsers deletes the users a filter matches.
func (s *Server) DeleteUsers(ctx context.Context, request *usersv1.DeleteUsersRequest) (*usersv1.DeleteUsersResponse, error) {
	count, err := s.table.DeleteMany(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &usersv1.DeleteUsersResponse{Count: count}, nil
}
