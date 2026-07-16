package snowflakegrpc

import (
	"context"

	snowflakev1 "github.com/summer/quick_match/api/snowflake/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Generator interface {
	NextID() (int64, error)
}

type Server struct {
	snowflakev1.UnimplementedSnowflakeServiceServer

	generator Generator
}

func NewServer(generator Generator) *Server {
	return &Server{generator: generator}
}

func (s *Server) NextID(context.Context, *snowflakev1.NextIDRequest) (*snowflakev1.NextIDResponse, error) {
	if s.generator == nil {
		return nil, status.Error(codes.FailedPrecondition, "snowflake generator is not configured")
	}

	id, err := s.generator.NextID()
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	if id <= 0 {
		return nil, status.Error(codes.Internal, "generated id must be positive")
	}

	return &snowflakev1.NextIDResponse{Id: id}, nil
}
