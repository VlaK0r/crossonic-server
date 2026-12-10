package repos

import (
	"context"
	"time"
)

type User struct {
	Name              string  `db:"name"`
	EncryptedPassword []byte  `db:"encrypted_password"`
	HashedPassword    *string `db:"hashed_password"`
	IsAdmin           bool    `db:"is_admin"`

	ListenBrainzUsername       *string `db:"listenbrainz_username"`
	EncryptedListenBrainzToken []byte  `db:"encrypted_listenbrainz_token"`
	ListenBrainzScrobble       bool    `db:"listenbrainz_scrobble"`
	ListenBrainzSyncFeedback   bool    `db:"listenbrainz_sync_feedback"`
}

type APIKey struct {
	User        string    `db:"user_name"`
	Name        string    `db:"name"`
	HashedValue []byte    `db:"value_hash"`
	Created     time.Time `db:"created"`
}

type UpdateListenBrainzSettingsParams struct {
	Scrobble     Optional[bool]
	SyncFeedback Optional[bool]
}

type UpdateUserParams struct {
	Name     Optional[string]
	Password Optional[string]
}

type UserRepository interface {
	Create(ctx context.Context, name, password string) error
	UpdateListenBrainzConnection(ctx context.Context, user string, lbUsername, lbToken *string) error
	UpdateListenBrainzSettings(ctx context.Context, user string, params UpdateListenBrainzSettingsParams) error
	FindAll(ctx context.Context) ([]*User, error)
	FindByName(ctx context.Context, name string) (*User, error)
	Update(ctx context.Context, name string, params UpdateUserParams) error
	SetAdmin(ctx context.Context, name string, isAdmin bool) error
	DeleteByName(ctx context.Context, name string) error
	CreateAPIKey(ctx context.Context, user, name string) (string, error)
	FindAPIKeys(ctx context.Context, user string) ([]*APIKey, error)
	DeleteAPIKey(ctx context.Context, user, name string) error
	FindUserNameByAPIKey(ctx context.Context, apiKey string) (string, error)
}
