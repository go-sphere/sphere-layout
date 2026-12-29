package api

import (
	"context"
	"unicode/utf8"

	apiv1 "github.com/go-sphere/sphere-layout/api/api/v1"
	"github.com/go-sphere/sphere-layout/internal/pkg/auth"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/ent"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/ent/user"
	"github.com/go-sphere/sphere-layout/internal/pkg/password"
	"github.com/go-sphere/sphere/utils/secure"
)

var _ apiv1.AuthServiceHTTPServer = (*Service)(nil)

func (s *Service) RegisterWithPassword(ctx context.Context, request *apiv1.RegisterWithPasswordRequest) (*apiv1.RegisterWithPasswordResponse, error) {
	username := auth.NormalizeUsername(request.Username)
	if utf8.RuneCountInString(username) < 3 || len(username) > 64 {
		return nil, apiv1.AuthError_AUTH_ERROR_INVALID_USERNAME
	}
	release, err := password.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	hashed, err := secure.CryptPassword(request.Password)
	if err != nil {
		return nil, err
	}
	registered, err := s.db.User.Create().
		SetUsername(username).
		SetPassword(hashed).
		Save(ctx)
	if err != nil {
		if ent.IsConstraintError(err) {
			return nil, apiv1.AuthError_AUTH_ERROR_USERNAME_TAKEN
		}
		return nil, err
	}
	token, err := s.issueUserToken(ctx, registered)
	if err != nil {
		return nil, err
	}
	return &apiv1.RegisterWithPasswordResponse{Token: token, User: s.render.User(registered)}, nil
}

func (s *Service) LoginWithPassword(ctx context.Context, request *apiv1.LoginWithPasswordRequest) (*apiv1.LoginWithPasswordResponse, error) {
	release, err := password.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	username := auth.NormalizeUsername(request.Username)
	registered, err := s.db.User.Query().Where(user.UsernameEQ(username)).Only(ctx)
	if ent.IsNotFound(err) {
		// As slow as a wrong password, so it does not tell who has an account.
		password.Match(request.Password, "")
		return nil, apiv1.AuthError_AUTH_ERROR_INVALID_CREDENTIALS
	}
	if err != nil {
		return nil, err
	}
	if !password.Match(request.Password, registered.Password) {
		return nil, apiv1.AuthError_AUTH_ERROR_INVALID_CREDENTIALS
	}
	token, err := s.issueUserToken(ctx, registered)
	if err != nil {
		return nil, err
	}
	return &apiv1.LoginWithPasswordResponse{Token: token, User: s.render.User(registered)}, nil
}

// issueUserToken is the extension seam for additional identity providers:
// provider-specific code resolves a local User, then reuses token issuance.
func (s *Service) issueUserToken(ctx context.Context, registered *ent.User) (string, error) {
	return s.authorizer.GenerateToken(ctx, auth.RenderClaims(registered, auth.AppTokenValidDuration))
}
