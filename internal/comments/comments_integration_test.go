//go:build integration

package comments_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	commentsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/comments/v1"
	commonv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/common/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/comments"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/comments/migrations"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/testenv"
)

const (
	alice = "0193b3a4-7c1e-7cc0-8000-00000000000a"
	bob   = "0193b3a4-7c1e-7cc0-8000-00000000000b"
	post  = "0193b3a4-7c1e-7cc0-8000-0000000000aa"
	other = "0193b3a4-7c1e-7cc0-8000-0000000000bb"
)

func TestComments(t *testing.T) {
	database := testenv.Database(t, migrations.FS)
	conn := testenv.Serve(t, func(server *grpc.Server) {
		commentsv1.RegisterCommentServiceServer(server, comments.NewServer(database))
	})
	client := commentsv1.NewCommentServiceClient(conn)
	ctx := context.Background()

	create := func(text, author, post string) *commentsv1.Comment {
		response, err := client.CreateComment(ctx, &commentsv1.CreateCommentRequest{Text: text, AuthorId: author, PostId: post})
		require.NoError(t, err)

		return response.GetComment()
	}

	first := create("First!", alice, post)
	create("Nice post", bob, post)
	create("Elsewhere", bob, other)

	page, err := client.ListComments(ctx, &commentsv1.ListCommentsRequest{Query: &commonv1.Query{Where: `{"postId":"` + post + `"}`}})
	require.NoError(t, err)
	require.Len(t, page.GetEdges(), 2)
	assert.Equal(t, "First!", page.GetEdges()[0].GetNode().GetText())
	assert.Equal(t, alice, page.GetEdges()[0].GetNode().GetAuthorId())
	assert.Equal(t, post, page.GetEdges()[0].GetNode().GetPostId())

	mask := &fieldmaskpb.FieldMask{Paths: []string{"text"}}

	_, err = client.UpdateComment(ctx, &commentsv1.UpdateCommentRequest{Comment: &commentsv1.Comment{Id: first.GetId(), Text: "Hijacked"}, UpdateMask: mask, ActorId: bob})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	updated, err := client.UpdateComment(ctx, &commentsv1.UpdateCommentRequest{Comment: &commentsv1.Comment{Id: first.GetId(), Text: "First, edited"}, UpdateMask: mask, ActorId: alice})
	require.NoError(t, err)
	assert.Equal(t, "First, edited", updated.GetComment().GetText())
	assert.EqualValues(t, 1, updated.GetComment().GetVersion())

	count, err := client.CountComments(ctx, &commentsv1.CountCommentsRequest{Where: `{"authorId":"` + bob + `"}`})
	require.NoError(t, err)
	assert.EqualValues(t, 2, count.GetCount())

	deleted, err := client.DeleteComments(ctx, &commentsv1.DeleteCommentsRequest{Where: `{"postId":"` + post + `"}`})
	require.NoError(t, err)
	assert.EqualValues(t, 2, deleted.GetCount())

	batch, err := client.BatchGetComments(ctx, &commentsv1.BatchGetCommentsRequest{Ids: []string{first.GetId()}})
	require.NoError(t, err)
	assert.Empty(t, batch.GetComments())
}
