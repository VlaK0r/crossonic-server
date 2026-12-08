package mockdb

import (
	"context"

	"github.com/juho05/crossonic-server/repos"
)

type QueueRepository struct {
	FindAllMock  func(ctx context.Context, user string) ([]*repos.Queue, error)
	FindByIDMock func(ctx context.Context, user, id string) (*repos.Queue, error)
	SaveMock     func(ctx context.Context, user string, queue repos.Queue) (*repos.Queue, error)
	DeleteMock   func(ctx context.Context, user, id string) error
}

func (q QueueRepository) FindAll(ctx context.Context, user string) ([]*repos.Queue, error) {
	if q.FindAllMock != nil {
		return q.FindAllMock(ctx, user)
	}
	panic("not implemented")
}

func (q QueueRepository) FindByID(ctx context.Context, user, id string) (*repos.Queue, error) {
	if q.FindByIDMock != nil {
		return q.FindByIDMock(ctx, user, id)
	}
	panic("not implemented")
}

func (q QueueRepository) Save(ctx context.Context, user string, queue repos.Queue) (*repos.Queue, error) {
	if q.SaveMock != nil {
		return q.SaveMock(ctx, user, queue)
	}
	panic("not implemented")
}

func (q QueueRepository) Delete(ctx context.Context, user, id string) error {
	if q.DeleteMock != nil {
		return q.DeleteMock(ctx, user, id)
	}
	panic("not implemented")
}
