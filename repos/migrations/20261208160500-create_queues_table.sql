-- +migrate Up
CREATE TABLE queues (
  owner text NOT NULL REFERENCES users(name) ON DELETE CASCADE,
  id text NOT NULL,
  name text NOT NULL,
  current_index int NOT NULL DEFAULT -1 CHECK (current_index >= -1),
  loop boolean NOT NULL DEFAULT false,
  revision bigint NOT NULL DEFAULT 1,
  updated timestamptz NOT NULL DEFAULT NOW(),
  PRIMARY KEY (owner, id)
);

CREATE INDEX queues_owner_name ON queues (owner, lower(name));

CREATE TABLE queue_song (
  owner text NOT NULL,
  queue_id text NOT NULL,
  song_id text NOT NULL REFERENCES songs(id) ON DELETE CASCADE,
  track int NOT NULL CHECK (track >= 0),
  PRIMARY KEY (owner, queue_id, track),
  FOREIGN KEY (owner, queue_id) REFERENCES queues(owner, id) ON DELETE CASCADE
);

-- +migrate Down
DROP TABLE queue_song;
DROP TABLE queues;
