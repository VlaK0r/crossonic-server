package postgres

import (
	"context"
	"fmt"

	"github.com/juho05/crossonic-server/repos"
	"github.com/nullism/bqb"
)

type queueRepository struct {
	db executer
	tx func(ctx context.Context, fn func(q queueRepository) error) error
}

func (q queueRepository) FindAll(ctx context.Context, user string) ([]*repos.Queue, error) {
	query := bqb.New(`SELECT queues.id, queues.name, queues.current_index, queues.loop,
		queues.revision, queues.updated, COUNT(queue_song.track) AS track_count
		FROM queues
		LEFT JOIN queue_song ON queue_song.owner = queues.owner AND queue_song.queue_id = queues.id
		WHERE queues.owner = ?
		GROUP BY queues.owner, queues.id
		ORDER BY (queues.id = 'crossonic_default') DESC, lower(queues.name), queues.id`, user)
	return selectQuery[*repos.Queue](ctx, q.db, query)
}

func (q queueRepository) FindByID(ctx context.Context, user, id string) (*repos.Queue, error) {
	queue, err := getQuery[*repos.Queue](ctx, q.db, bqb.New(`SELECT id, name, current_index, loop, revision, updated
		FROM queues WHERE owner = ? AND id = ?`, user, id))
	if err != nil {
		return nil, err
	}
	queue.SongIDs, err = selectQuery[string](ctx, q.db, bqb.New(`SELECT song_id FROM queue_song
		WHERE owner = ? AND queue_id = ? ORDER BY track`, user, id))
	if err != nil {
		return nil, fmt.Errorf("get queue tracks: %w", err)
	}
	queue.TrackCount = len(queue.SongIDs)
	if queue.CurrentIndex >= queue.TrackCount {
		queue.CurrentIndex = queue.TrackCount - 1
	}
	return queue, nil
}

func (q queueRepository) Save(ctx context.Context, user string, queue repos.Queue) (*repos.Queue, error) {
	var saved *repos.Queue
	err := q.tx(ctx, func(q queueRepository) error {
		var err error
		saved, err = getQuery[*repos.Queue](ctx, q.db, bqb.New(`INSERT INTO queues
			(owner, id, name, current_index, loop, revision, updated)
			VALUES (?, ?, ?, ?, ?, 1, NOW())
			ON CONFLICT (owner, id) DO UPDATE SET
				name = EXCLUDED.name,
				current_index = EXCLUDED.current_index,
				loop = EXCLUDED.loop,
				revision = queues.revision + 1,
				updated = NOW()
			RETURNING id, name, current_index, loop, revision, updated`,
			user, queue.ID, queue.Name, queue.CurrentIndex, queue.Loop))
		if err != nil {
			return fmt.Errorf("upsert queue: %w", err)
		}

		if err := executeQuery(ctx, q.db, bqb.New("DELETE FROM queue_song WHERE owner = ? AND queue_id = ?", user, queue.ID)); err != nil {
			return fmt.Errorf("replace queue tracks: delete old tracks: %w", err)
		}

		offset := 0
		err = execBatch(queue.SongIDs, func(ids []string) error {
			values := bqb.Optional("")
			for i, songID := range ids {
				values.Comma("(?, ?, ?, ?)", user, queue.ID, offset+i, songID)
			}
			if len(ids) == 0 {
				return nil
			}
			if err := executeQuery(ctx, q.db, bqb.New("INSERT INTO queue_song (owner, queue_id, track, song_id) VALUES ?", values)); err != nil {
				return err
			}
			offset += len(ids)
			return nil
		})
		if err != nil {
			return fmt.Errorf("replace queue tracks: insert tracks: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	saved.SongIDs = append([]string(nil), queue.SongIDs...)
	saved.TrackCount = len(queue.SongIDs)
	return saved, nil
}

func (q queueRepository) Delete(ctx context.Context, user, id string) error {
	return executeQueryExpectAffectedRows(ctx, q.db, bqb.New("DELETE FROM queues WHERE owner = ? AND id = ?", user, id))
}
