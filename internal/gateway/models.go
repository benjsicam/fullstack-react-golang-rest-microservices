package gateway

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	commentsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/comments/v1"
	commonv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/common/v1"
	postsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/posts/v1"
	usersv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/users/v1"
)

// The names of the types are the names of their schemas in the OpenAPI document, which the web app's types are
// generated from: changing one changes the API.

// PublicUser is a user as others see it: as the author of a post or comment. It leaves out the email, which only the
// account's owner sees (see User).
type PublicUser struct {
	ID        string `json:"id" format:"uuid"`
	Name      string `json:"name"`
	Age       *int32 `json:"age" required:"false" nullable:"true" minimum:"0"`
	CreatedAt string `json:"createdAt" format:"date-time"`
	UpdatedAt string `json:"updatedAt" format:"date-time"`
	Version   int32  `json:"version"`
}

// User is the signed-in user's own account. The password hash is never part of the API.
type User struct {
	ID        string `json:"id" format:"uuid"`
	Name      string `json:"name"`
	Email     string `json:"email" format:"email"`
	Age       *int32 `json:"age" required:"false" nullable:"true" minimum:"0"`
	CreatedAt string `json:"createdAt" format:"date-time"`
	UpdatedAt string `json:"updatedAt" format:"date-time"`
	Version   int32  `json:"version"`
}

// Post is a post, with its author when it was expanded.
type Post struct {
	ID        string      `json:"id" format:"uuid"`
	Title     string      `json:"title"`
	Body      string      `json:"body"`
	Published bool        `json:"published" doc:"Whether the post is out, or still a draft"`
	AuthorID  string      `json:"authorId" format:"uuid"`
	Author    *PublicUser `json:"author,omitempty" doc:"The author, with expand=author"`
	CreatedAt string      `json:"createdAt" format:"date-time"`
	UpdatedAt string      `json:"updatedAt" format:"date-time"`
	Version   int32       `json:"version"`
}

// Comment is a comment, with its author and post when they were expanded.
type Comment struct {
	ID        string      `json:"id" format:"uuid"`
	Text      string      `json:"text"`
	AuthorID  string      `json:"authorId" format:"uuid"`
	Author    *PublicUser `json:"author,omitempty" doc:"The author, with expand=author"`
	PostID    string      `json:"postId" format:"uuid"`
	Post      *Post       `json:"post,omitempty" doc:"The post, with expand=post"`
	CreatedAt string      `json:"createdAt" format:"date-time"`
	UpdatedAt string      `json:"updatedAt" format:"date-time"`
	Version   int32       `json:"version"`
}

// PageInfo is where a page of a list stands, and the cursors to the pages around it.
type PageInfo struct {
	StartCursor     string `json:"startCursor" doc:"The cursor of the first record of the page"`
	EndCursor       string `json:"endCursor" doc:"The cursor of the last record of the page"`
	HasNextPage     bool   `json:"hasNextPage"`
	HasPreviousPage bool   `json:"hasPreviousPage"`
}

// UsersPage is a page of users.
type UsersPage struct {
	Data     []PublicUser `json:"data"`
	PageInfo PageInfo     `json:"pageInfo"`
}

// PostsPage is a page of posts.
type PostsPage struct {
	Data     []Post   `json:"data"`
	PageInfo PageInfo `json:"pageInfo"`
}

// CommentsPage is a page of comments.
type CommentsPage struct {
	Data     []Comment `json:"data"`
	PageInfo PageInfo  `json:"pageInfo"`
}

// Count is how many records match.
type Count struct {
	Count int32 `json:"count"`
}

// timestamp is a protobuf time as the API writes it: ISO 8601, in UTC, to the millisecond.
func timestamp(t *timestamppb.Timestamp) string {
	return t.AsTime().UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func toPageInfo(info *commonv1.PageInfo) PageInfo {
	return PageInfo{
		StartCursor:     info.GetStartCursor(),
		EndCursor:       info.GetEndCursor(),
		HasNextPage:     info.GetHasNextPage(),
		HasPreviousPage: info.GetHasPreviousPage(),
	}
}

func toUser(user *usersv1.User) User {
	return User{
		ID:        user.GetId(),
		Name:      user.GetName(),
		Email:     user.GetEmail(),
		Age:       user.Age,
		CreatedAt: timestamp(user.GetCreateTime()),
		UpdatedAt: timestamp(user.GetUpdateTime()),
		Version:   user.GetVersion(),
	}
}

func toPublicUser(user *usersv1.User) PublicUser {
	return PublicUser{
		ID:        user.GetId(),
		Name:      user.GetName(),
		Age:       user.Age,
		CreatedAt: timestamp(user.GetCreateTime()),
		UpdatedAt: timestamp(user.GetUpdateTime()),
		Version:   user.GetVersion(),
	}
}

func toPost(post *postsv1.Post, author *PublicUser) Post {
	return Post{
		ID:        post.GetId(),
		Title:     post.GetTitle(),
		Body:      post.GetBody(),
		Published: post.GetPublished(),
		AuthorID:  post.GetAuthorId(),
		Author:    author,
		CreatedAt: timestamp(post.GetCreateTime()),
		UpdatedAt: timestamp(post.GetUpdateTime()),
		Version:   post.GetVersion(),
	}
}

func toComment(comment *commentsv1.Comment, author *PublicUser, post *Post) Comment {
	return Comment{
		ID:        comment.GetId(),
		Text:      comment.GetText(),
		AuthorID:  comment.GetAuthorId(),
		Author:    author,
		PostID:    comment.GetPostId(),
		Post:      post,
		CreatedAt: timestamp(comment.GetCreateTime()),
		UpdatedAt: timestamp(comment.GetUpdateTime()),
		Version:   comment.GetVersion(),
	}
}
