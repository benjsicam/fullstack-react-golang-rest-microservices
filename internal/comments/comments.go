// Package comments is the comments microservice: the comments on the blog's posts, in PostgreSQL, with a read cache
// of comments by id in Redis.
package comments

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	commentsv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/comments/v1"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/entitycache"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/postgres"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/query"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/rpcerr"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/store"
)

// Name is the service's name.
const Name = "comments-svc"

// MsgNotAllowed is the error of a change to another user's comment.
const MsgNotAllowed = "You are not allowed to modify this comment."

func model(schema string) *query.Model {
	return &query.Model{
		Table: postgres.Table(schema, "comments"),
		Fields: map[string]query.Field{
			"id":        {Column: "id", Type: query.UUID},
			"text":      {Column: "text", Type: query.String, Nullable: true},
			"authorId":  {Column: "author", Type: query.UUID, Nullable: true},
			"postId":    {Column: "post", Type: query.UUID, Nullable: true},
			"createdAt": {Column: "created_at", Type: query.DateTime},
			"updatedAt": {Column: "updated_at", Type: query.DateTime},
			"version":   {Column: "version", Type: query.Int},
			// What the gateway keeps here of the post (see SetPostVisibility)
			"postDraft":    {Column: "post_draft", Type: query.Bool},
			"postAuthorId": {Column: "post_author", Type: query.UUID, Nullable: true},
		},
	}
}

var columns = []string{"id", "text", "author", "post", "created_at", "updated_at", "version", "post_draft", "post_author"}

func scan(collectable pgx.CollectableRow) (*commentsv1.Comment, error) {
	var (
		id                   uuid.UUID
		text                 *string
		author, post         uuid.NullUUID
		createdAt, updatedAt time.Time
		version              int32
		postDraft            bool
		postAuthor           uuid.NullUUID
	)

	if err := collectable.Scan(&id, &text, &author, &post, &createdAt, &updatedAt, &version, &postDraft, &postAuthor); err != nil {
		return nil, err
	}

	comment := &commentsv1.Comment{
		Id:         id.String(),
		CreateTime: timestamppb.New(createdAt),
		UpdateTime: timestamppb.New(updatedAt),
		Version:    version,
		PostDraft:  postDraft,
	}

	if postAuthor.Valid {
		comment.PostAuthorId = postAuthor.UUID.String()
	}

	if text != nil {
		comment.Text = *text
	}

	if author.Valid {
		comment.AuthorId = author.UUID.String()
	}

	if post.Valid {
		comment.PostId = post.UUID.String()
	}

	return comment, nil
}

var codec = entitycache.Codec[*commentsv1.Comment]{
	Marshal: func(comment *commentsv1.Comment) ([]byte, error) { return protojson.Marshal(comment) },
	Unmarshal: func(raw []byte) (*commentsv1.Comment, error) {
		comment := &commentsv1.Comment{}

		return comment, protojson.Unmarshal(raw, comment)
	},
	ID: (*commentsv1.Comment).GetId,
}

// Server is the CommentService.
type Server struct {
	commentsv1.UnimplementedCommentServiceServer

	table *store.Table[*commentsv1.Comment]
}

// NewServer is the CommentService over a database and its cache.
func NewServer(database service.Database) *Server {
	return &Server{table: &store.Table[*commentsv1.Comment]{
		DB:      database.Pool,
		Model:   model(database.Schema),
		Columns: columns,
		Scan:    scan,
		ID:      (*commentsv1.Comment).GetId,
		Cache:   entitycache.New(database.Redis, Name, "comment", database.Cache.TTLDuration(), codec, database.Logger),
	}}
}

// ListComments is a page of comments.
func (s *Server) ListComments(ctx context.Context, request *commentsv1.ListCommentsRequest) (*commentsv1.ListCommentsResponse, error) {
	q := request.GetQuery()

	comments, info, err := s.table.List(ctx, query.PageRequest{Where: q.GetWhere(), OrderBy: q.GetOrderBy(), Size: int(q.GetPageSize()), After: q.GetAfter(), Before: q.GetBefore()})
	if err != nil {
		return nil, err
	}

	edges := make([]*commentsv1.CommentEdge, len(comments))
	for i, comment := range comments {
		edges[i] = &commentsv1.CommentEdge{Node: comment, Cursor: query.EncodeCursor(comment.GetId())}
	}

	return &commentsv1.ListCommentsResponse{Edges: edges, PageInfo: service.PageInfo(info)}, nil
}

// GetComment is a comment, from the cache when it holds it.
func (s *Server) GetComment(ctx context.Context, request *commentsv1.GetCommentRequest) (*commentsv1.GetCommentResponse, error) {
	comment, ok, err := s.table.Get(ctx, request.GetId())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, rpcerr.NotFound()
	}

	return &commentsv1.GetCommentResponse{Comment: comment}, nil
}

// BatchGetComments are the comments of these ids that exist.
func (s *Server) BatchGetComments(ctx context.Context, request *commentsv1.BatchGetCommentsRequest) (*commentsv1.BatchGetCommentsResponse, error) {
	if err := service.CheckBatchSize(len(request.GetIds())); err != nil {
		return nil, err
	}

	comments, err := s.table.GetMany(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}

	return &commentsv1.BatchGetCommentsResponse{Comments: comments}, nil
}

// CountComments is how many comments a filter matches.
func (s *Server) CountComments(ctx context.Context, request *commentsv1.CountCommentsRequest) (*commentsv1.CountCommentsResponse, error) {
	count, err := s.table.Count(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &commentsv1.CountCommentsResponse{Count: count}, nil
}

// CreateComment creates a comment.
func (s *Server) CreateComment(ctx context.Context, request *commentsv1.CreateCommentRequest) (*commentsv1.CreateCommentResponse, error) {
	author, err := uuid.Parse(request.GetAuthorId())
	if err != nil {
		return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
	}

	post, err := uuid.Parse(request.GetPostId())
	if err != nil {
		return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
	}

	values := []store.Value{
		{Column: "text", Value: request.GetText()},
		{Column: "author", Value: author},
		{Column: "post", Value: post},
		{Column: "post_draft", Value: request.GetPostDraft()},
	}

	if request.GetPostAuthorId() != "" {
		postAuthor, err := uuid.Parse(request.GetPostAuthorId())
		if err != nil {
			return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
		}

		values = append(values, store.Value{Column: "post_author", Value: postAuthor})
	}

	comment, err := s.table.Insert(ctx, values...)
	if err != nil {
		return nil, err
	}

	return &commentsv1.CreateCommentResponse{Comment: comment}, nil
}

// UpdateComment changes the fields of the update mask, for the comment's author only.
func (s *Server) UpdateComment(ctx context.Context, request *commentsv1.UpdateCommentRequest) (*commentsv1.UpdateCommentResponse, error) {
	data := request.GetComment()

	values, err := service.MaskValues(request.GetUpdateMask(), map[string]store.Value{
		"text": {Column: "text", Value: data.GetText()},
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

	comment, err := s.table.Update(ctx, data.GetId(), values...)
	if err != nil {
		return nil, err
	}

	return &commentsv1.UpdateCommentResponse{Comment: comment}, nil
}

// DeleteComments deletes the comments a filter matches.
func (s *Server) DeleteComments(ctx context.Context, request *commentsv1.DeleteCommentsRequest) (*commentsv1.DeleteCommentsResponse, error) {
	count, err := s.table.DeleteMany(ctx, request.GetWhere())
	if err != nil {
		return nil, err
	}

	return &commentsv1.DeleteCommentsResponse{Count: count}, nil
}

// SetPostVisibility records, on every comment of a post, whether the post is a draft and who wrote it.
func (s *Server) SetPostVisibility(ctx context.Context, request *commentsv1.SetPostVisibilityRequest) (*commentsv1.SetPostVisibilityResponse, error) {
	post, err := uuid.Parse(request.GetPostId())
	if err != nil {
		return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
	}

	author, err := uuid.Parse(request.GetPostAuthorId())
	if err != nil {
		return nil, rpcerr.InvalidArgument(rpcerr.MsgInvalidData)
	}

	where, err := json.Marshal(map[string]string{"postId": post.String()})
	if err != nil {
		return nil, err
	}

	count, err := s.table.UpdateMany(ctx, string(where),
		store.Value{Column: "post_draft", Value: request.GetPostDraft()},
		store.Value{Column: "post_author", Value: author},
	)
	if err != nil {
		return nil, err
	}

	return &commentsv1.SetPostVisibilityResponse{Count: count}, nil
}
