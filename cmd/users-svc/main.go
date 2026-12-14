// The users microservice: accounts and credentials over gRPC.
package main

import (
	"google.golang.org/grpc"

	usersv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/users/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/users"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/users/migrations"
)

func main() {
	service.Main(func() {
		service.RunDatabaseService(service.DatabaseService{
			Name:       users.Name,
			Services:   []string{usersv1.UserService_ServiceDesc.ServiceName},
			Migrations: migrations.FS,
			Register: func(server *grpc.Server, database service.Database) {
				usersv1.RegisterUserServiceServer(server, users.NewServer(database))
			},
		})
	})
}
