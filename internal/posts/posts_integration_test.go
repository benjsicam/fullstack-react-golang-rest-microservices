//go:build integration

package posts_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	commonv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/common/v1"
	postsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/posts/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/testenv"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/posts"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/posts/migrations"
)

const (
	alice = "0193b3a4-7c1e-7cc0-8000-00000000000a"
	bob   = "0193b3a4-7c1e-7cc0-8000-00000000000b"
)

func TestPosts(t *testing.T) {
	database := testenv.Database(t, migrations.FS)
	conn := testenv.Serve(t, func(server *grpc.Server) { postsv1.RegisterPostServiceServer(server, posts.NewServer(database)) })
	client := postsv1.NewPostServiceClient(conn)
	ctx := context.Background()

	create := func(title string, published bool, author string) *postsv1.Post {
		response, err := client.CreatePost(ctx, &postsv1.CreatePostRequest{Title: title, Body: "Body of " + title, Published: published, AuthorId: author})
		require.NoError(t, err)

		return response.GetPost()
	}

	draft := create("Draft by Alice", false, alice)
	public := create("Go generics", true, alice)
	create("Bob's post", true, bob)

	_, err := client.CreatePost(ctx, &postsv1.CreatePostRequest{Title: "x", AuthorId: "nope"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	t.Run("visibility filter", func(t *testing.T) {
		where := `{"OR":[{"published":true},{"authorId":"` + bob + `"}]}`
		page, err := client.ListPosts(ctx, &postsv1.ListPostsRequest{Query: &commonv1.Query{Where: where, OrderBy: `[{"createdAt":"desc"}]`}})
		require.NoError(t, err)
		require.Len(t, page.GetEdges(), 2)
		assert.Equal(t, "Bob's post", page.GetEdges()[0].GetNode().GetTitle())

		count, err := client.CountPosts(ctx, &postsv1.CountPostsRequest{Where: `{"title":{"contains":"GO","mode":"insensitive"}}`})
		require.NoError(t, err)
		assert.EqualValues(t, 1, count.GetCount())

		for where, want := range map[string]int32{
			`{"title":{"in":["GO GENERICS","bob's POST"],"mode":"insensitive"}}`: 2,
			`{"title":{"notIn":["go generics"],"mode":"insensitive"}}`:           2,
			`{"title":{"in":["GO GENERICS"]}}`:                                   0,
		} {
			count, err := client.CountPosts(ctx, &postsv1.CountPostsRequest{Where: where})
			require.NoError(t, err, where)
			assert.Equal(t, want, count.GetCount(), where)
		}
	})

	t.Run("only the author may update", func(t *testing.T) {
		mask := &fieldmaskpb.FieldMask{Paths: []string{"published"}}

		_, err := client.UpdatePost(ctx, &postsv1.UpdatePostRequest{Post: &postsv1.Post{Id: draft.GetId(), Published: true}, UpdateMask: mask, ActorId: bob})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Equal(t, posts.MsgNotAllowed, status.Convert(err).Message())

		updated, err := client.UpdatePost(ctx, &postsv1.UpdatePostRequest{Post: &postsv1.Post{Id: draft.GetId(), Published: true}, UpdateMask: mask, ActorId: alice})
		require.NoError(t, err)
		assert.True(t, updated.GetPost().GetPublished())
		assert.Equal(t, "Draft by Alice", updated.GetPost().GetTitle())

		_, err = client.UpdatePost(ctx, &postsv1.UpdatePostRequest{Post: &postsv1.Post{Id: bob}, UpdateMask: mask, ActorId: alice})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("batch get and delete", func(t *testing.T) {
		batch, err := client.BatchGetPosts(ctx, &postsv1.BatchGetPostsRequest{Ids: []string{public.GetId(), draft.GetId()}})
		require.NoError(t, err)
		assert.Len(t, batch.GetPosts(), 2)

		deleted, err := client.DeletePosts(ctx, &postsv1.DeletePostsRequest{Where: `{"id":"` + public.GetId() + `","authorId":"` + bob + `"}`})
		require.NoError(t, err)
		assert.EqualValues(t, 0, deleted.GetCount(), "not Bob's")

		deleted, err = client.DeletePosts(ctx, &postsv1.DeletePostsRequest{Where: `{"authorId":"` + alice + `"}`})
		require.NoError(t, err)
		assert.EqualValues(t, 2, deleted.GetCount())

		_, err = client.GetPost(ctx, &postsv1.GetPostRequest{Id: public.GetId()})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})
}
