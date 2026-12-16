package gateway

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commentsv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/comments/v1"
	postsv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/posts/v1"
)

type visibilityPosts struct {
	postsv1.PostServiceClient

	post *postsv1.Post
	err  error
}

func (f *visibilityPosts) GetPost(context.Context, *postsv1.GetPostRequest, ...grpc.CallOption) (*postsv1.GetPostResponse, error) {
	return &postsv1.GetPostResponse{Post: f.post}, f.err
}

type visibilityComments struct {
	commentsv1.CommentServiceClient

	calls         []string
	visibilityErr error
}

func (f *visibilityComments) SetPostVisibility(_ context.Context, in *commentsv1.SetPostVisibilityRequest, _ ...grpc.CallOption) (*commentsv1.SetPostVisibilityResponse, error) {
	if in.GetPostDraft() {
		f.calls = append(f.calls, "hide")
	} else {
		f.calls = append(f.calls, "show")
	}

	return &commentsv1.SetPostVisibilityResponse{}, f.visibilityErr
}

func (f *visibilityComments) DeleteComments(_ context.Context, in *commentsv1.DeleteCommentsRequest, _ ...grpc.CallOption) (*commentsv1.DeleteCommentsResponse, error) {
	f.calls = append(f.calls, "delete "+in.GetWhere())

	return &commentsv1.DeleteCommentsResponse{Count: 1}, nil
}

func newVisibilityGateway(t *testing.T, post *postsv1.Post, postErr, visibilityErr error) (*Gateway, *visibilityComments) {
	t.Helper()

	g, _ := newTestGateway(t)
	comments := &visibilityComments{visibilityErr: visibilityErr}
	g.clients.Posts = &visibilityPosts{post: post, err: postErr}
	g.clients.Comments = comments

	return g, comments
}

func newComment() *commentsv1.Comment {
	return &commentsv1.Comment{Id: "c1", PostId: "p1", AuthorId: "u2"}
}

func TestRecheckCommentVisibilityTakesTheCommentBackWhenHidingFails(t *testing.T) {
	unavailable := status.Error(codes.Unavailable, "unavailable")
	g, comments := newVisibilityGateway(t, &postsv1.Post{Id: "p1", AuthorId: "u1", Published: false}, nil, unavailable)
	comment := newComment()

	err := g.recheckCommentVisibility(t.Context(), comment)

	require.ErrorIs(t, err, unavailable)
	assert.Equal(t, []string{"hide", "delete " + whereJSON(Where{"id": "c1"})}, comments.calls)
	assert.True(t, comment.GetPostDraft())
}

func TestRecheckCommentVisibilityHidesTheCommentsOfADraft(t *testing.T) {
	g, comments := newVisibilityGateway(t, &postsv1.Post{Id: "p1", AuthorId: "u1", Published: false}, nil, nil)
	comment := newComment()

	require.NoError(t, g.recheckCommentVisibility(t.Context(), comment))
	assert.Equal(t, []string{"hide"}, comments.calls)
	assert.True(t, comment.GetPostDraft())
}

func TestRecheckCommentVisibilityLeavesTheCommentsOfAPublishedPost(t *testing.T) {
	for name, postErr := range map[string]error{"published": nil, "unreadable": status.Error(codes.Unavailable, "unavailable")} {
		t.Run(name, func(t *testing.T) {
			g, comments := newVisibilityGateway(t, &postsv1.Post{Id: "p1", AuthorId: "u1", Published: true}, postErr, nil)
			comment := newComment()

			require.NoError(t, g.recheckCommentVisibility(t.Context(), comment))
			assert.Empty(t, comments.calls)
			assert.False(t, comment.GetPostDraft())
		})
	}
}
