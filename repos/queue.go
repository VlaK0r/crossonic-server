package repos

import (
	"context"
	"time"
)

type Queue struct {
	ID           string    `db:"id"`
	Name         string    `db:"name"`
	CurrentIndex int       `db:"current_index"`
	Loop         bool      `db:"loop"`
	Revision     int64     `db:"revision"`
	Updated      time.Time `db:"updated"`
	TrackCount   int       `db:"track_count"`
	SongIDs      []string  `db:"-"`
}

type QueueRepository interface {
	FindAll(ctx context.Context, user string) ([]*Queue, error)
	FindByID(ctx context.Context, user, id string) (*Queue, error)
	Save(ctx context.Context, user string, queue Queue) (*Queue, error)
	Delete(ctx context.Context, user, id string) error
}
