package api

import (
	"context"

	"github.com/go-sphere/httpx"
	apiv1 "github.com/go-sphere/sphere-layout/api/api/v1"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/ent"
)

var _ apiv1.UserServiceHTTPServer = (*Service)(nil)

func (s *Service) GetCurrentUser(ctx context.Context, request *apiv1.GetCurrentUserRequest) (*apiv1.GetCurrentUserResponse, error) {
	id, err := s.GetCurrentID(ctx)
	if err != nil {
		return nil, err
	}
	me, err := s.db.User.Get(ctx, id)
	if ent.IsNotFound(err) {
		return nil, httpx.NewUnauthorizedError("user not found")
	}
	if err != nil {
		return nil, err
	}
	return &apiv1.GetCurrentUserResponse{
		User: s.render.User(me),
	}, nil
}
