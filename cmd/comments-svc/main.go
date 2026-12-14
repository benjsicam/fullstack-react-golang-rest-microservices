// The comments microservice: the blog's comments over gRPC.
package main

import (
	"google.golang.org/grpc"

	commentsv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/comments/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/comments"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/comments/migrations"
)

func main() {
	service.Main(func() {
		service.RunDatabaseService(service.DatabaseService{
			Name:       comments.Name,
			Services:   []string{commentsv1.CommentService_ServiceDesc.ServiceName},
			Migrations: migrations.FS,
			Register: func(server *grpc.Server, database service.Database) {
				commentsv1.RegisterCommentServiceServer(server, comments.NewServer(database))
			},
		})
	})
}
