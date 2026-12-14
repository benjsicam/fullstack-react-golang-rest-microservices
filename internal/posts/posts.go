// Package posts is the posts microservice: the posts of the blog, in PostgreSQL, with a read cache of posts by id in
// Redis.
package posts

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	postsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/posts/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/entitycache"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/postgres"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/query"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/rpcerr"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/store"
)

// Name is the service's name.
const Name = "posts-svc"

// MsgNotAllowed is the error of a change to another user's post.
const MsgNotAllowed = "You are not allowed to modify this post."

func model(schema string) *query.Model {
	return &query.Model{
		Table: postgres.Table(schema, "posts"),
		Fields: map[string]query.Field{
			"id":        {Column: "id", Type: query.UUID},
			"title":     {Column: "title", Type: query.String},
			"body":      {Column: "body", Type: query.String, Nullable: true},
			"published": {Column: "published", Type: query.Bool, Nullable: true},
			"authorId":  {Column: "author", Type: query.UUID, Nullable: true},
			"createdAt": {Column: "created_at", Type: query.DateTime},
			"updatedAt": {Column: "updated_at", Type: query.DateTime},
			"version":   {Column: "version", Type: query.Int},
		},
	}
}

var columns = []string{"id", "title", "body", "published", "author", "created_at", "updated_at", "version"}

func scan(collectable pgx.CollectableRow) (*postsv1.Post, error) {
	var (
		id                   uuid.UUID
		title                string
		body                 *string
		published            *bool
		author               uuid.NullUUID
		createdAt, updatedAt time.Time
		version              int32
	)

	if err := collectable.Scan(&id, &title, &body, &published, &author, &createdAt, &updatedAt, &version); err != nil {
		return nil, err
	}

	post := &postsv1.Post{
		Id:         id.String(),
		Title:      title,
		CreateTime: timestamppb.New(createdAt),
		UpdateTime: timestamppb.New(updatedAt),
		Version:    version,
	}

	if body != nil {
		post.Body = *body
	}

	if published != nil {
		post.Published = *published
	}

	if author.Valid {
		post.AuthorId = author.UUID.String()
	}

	return post, nil
}

var codec = entitycache.Codec[*postsv1.Post]{
	Marshal: func(post *postsv1.Post) ([]byte, error) { return protojson.Marshal(post) },
	Unmarshal: func(raw []byte) (*postsv1.Post, error) {
		post := &postsv1.Post{}

		return post, protojson.Unmarshal(raw, post)
	},
	ID: (*postsv1.Post).GetId,
}

// Server is the PostService.
type Server struct {
	postsv1.UnimplementedPostServiceServer

	table *store.Table[*postsv1.Post]
}

// NewServer is the PostService over a database and its cache.
func NewServer(database service.Database) *Server {
	return &Server{table: &store.Table[*postsv1.Post]{
		DB:      database.Pool,
		Model:   model(database.Schema),
		Columns: columns,
		Scan:    scan,
		ID:      (*postsv1.Post).GetId,
		Cache:   entitycache.New(database.Redis, Name, "post", database.Cache.TTLDuration(), codec, database.Logger),
	}}
}

// ListPosts is a page of posts.
func (s *Server) ListPosts(ctx context.Context, request *postsv1.ListPostsRequest) (*postsv1.ListPostsResponse, error) {
	q := request.GetQuery()

	posts, info, err := s.table.List(ctx, query.PageRequest{Where: q.GetWhere(), OrderBy: q.GetOrderBy(), Size: int(q.GetPageSize()), After: q.GetAfter(), Before: q.GetBefore()})
	if err != nil {
		return nil, err
	}

	edges := make([]*postsv1.PostEdge, len(posts))
	for i, post := range posts {
		edges[i] = &postsv1.PostEdge{Node: post, Cursor: query.EncodeCursor(post.GetId())}
	}

	return &postsv1.ListPostsResponse{Edges: edges, PageInfo: service.PageInfo(info)}, nil
}

// GetPost is a post, from the cache when it holds it.
func (s *Server) GetPost(ctx context.Context, request *postsv1.GetPostRequest) (*postsv1.GetPostResponse, error) {
	post, ok, err := s.table.Get(ctx, request.GetId())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, rpcerr.NotFound()
	}

	return &postsv1.GetPostResponse{Post: post}, nil
}

// BatchGetPosts are the posts of these ids that exist.
func (s *Server) BatchGetPosts(ctx context.Context, request *postsv1.BatchGetPostsRequest) (*postsv1.BatchGetPostsResponse, error) {
	if err := service.CheckBatchSize(len(request.GetIds())); err != nil {
		return nil, err
	}

	posts, err := s.table.GetMany(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}

	return &postsv1.BatchGetPostsResponse{Posts: posts}, nil
}

// CountPosts is how many posts a filter matches.
func (s *Server) CountPosts(ctx context.Context, request *postsv1.CountPostsRequest) (*postsv1.CountPostsResponse, error) {
	count, err := s.table.Count(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &postsv1.CountPostsResponse{Count: count}, nil
}

// CreatePost creates a post.
func (s *Server) CreatePost(ctx context.Context, request *postsv1.CreatePostRequest) (*postsv1.CreatePostResponse, error) {
	author, err := uuid.Parse(request.GetAuthorId())
	if err != nil {
		return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
	}

	post, err := s.table.Insert(ctx,
		store.Value{Column: "title", Value: request.GetTitle()},
		store.Value{Column: "body", Value: request.GetBody()},
		store.Value{Column: "published", Value: request.GetPublished()},
		store.Value{Column: "author", Value: author},
	)
	if err != nil {
		return nil, err
	}

	return &postsv1.CreatePostResponse{Post: post}, nil
}

// UpdatePost changes the fields of the update mask, for the post's author only.
func (s *Server) UpdatePost(ctx context.Context, request *postsv1.UpdatePostRequest) (*postsv1.UpdatePostResponse, error) {
	data := request.GetPost()

	values, err := service.MaskValues(request.GetUpdateMask(), map[string]store.Value{
		"title":     {Column: "title", Value: data.GetTitle()},
		"body":      {Column: "body", Value: data.GetBody()},
		"published": {Column: "published", Value: data.GetPublished()},
	})
	if err != nil {
		return nil, err
	}

	current, ok, err := s.table.Get(ctx, data.GetId())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, rpcerr.NotFound()
	}

	if current.GetAuthorId() != request.GetActorId() {
		return nil, status.Error(codes.PermissionDenied, MsgNotAllowed)
	}

	post, err := s.table.Update(ctx, data.GetId(), values...)
	if err != nil {
		return nil, err
	}

	return &postsv1.UpdatePostResponse{Post: post}, nil
}

// DeletePosts deletes the posts a filter matches.
func (s *Server) DeletePosts(ctx context.Context, request *postsv1.DeletePostsRequest) (*postsv1.DeletePostsResponse, error) {
	count, err := s.table.DeleteMany(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &postsv1.DeletePostsResponse{Count: count}, nil
}
