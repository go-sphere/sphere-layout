package dao

import (
	"context"

	"github.com/go-sphere/sphere-layout/internal/pkg/conv"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/ent"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/ent/user"
)

func (d *Dao) GetUsers(ctx context.Context, ids []int64) (map[int64]*ent.User, error) {
	unique := conv.UniqueSorted(ids)
	if len(unique) == 0 {
		return map[int64]*ent.User{}, nil
	}
	users, err := d.User.Query().Where(user.IDIn(unique...)).All(ctx)
	if err != nil {
		return nil, err
	}
	userMap := make(map[int64]*ent.User, len(users))
	for _, u := range users {
		userMap[u.ID] = u
	}
	return userMap, nil
}
