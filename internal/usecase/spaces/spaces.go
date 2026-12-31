// Package spaces holds what money belongs to: a person's personal space, and who may reach which.
package spaces

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

type Service struct {
	repo domain.SpaceRepository
}

func NewService(repo domain.SpaceRepository) *Service { return &Service{repo: repo} }

// List is the spaces me is a member of, their personal one first.
func (s *Service) List(ctx context.Context, me domain.User) ([]domain.Space, error) {
	return s.repo.ListSpaces(ctx, me.ID)
}

// Access is me in the space of id: ErrNotFound when they aren't a member, admins included, or there's no such space.
func (s *Service) Access(ctx context.Context, me domain.User, id string) (domain.Access, error) {
	if !ids.Valid(id) {
		return domain.Access{}, domain.ErrNotFound
	}
	sp, err := s.repo.GetSpace(ctx, me.ID, id)
	return domain.Access{Space: sp, User: me}, err
}

// AccessKipitid is Access for kipitid's id of the space.
func (s *Service) AccessKipitid(ctx context.Context, me domain.User, kipitid string) (domain.Access, error) {
	sp, err := s.repo.GetKipitidSpace(ctx, me.ID, kipitid)
	return domain.Access{Space: sp, User: me}, err
}
