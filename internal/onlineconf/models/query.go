package models

import "encoding/json"

const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

type KeyFilter struct {
	ScopeID  *int64
	Type     *KeyType
	Search   string
	Page     PageRequest
	Readable *ReadableKeys
}

type ReadableKeys struct {
	IDs          []int64
	ConfigScopes []int64
	FlagScopes   []int64
}

type KeyDetails struct {
	ConfigKey
	Value             json.RawMessage
	Enabled           *bool
	RolloutPercentage *int16
}

type Snapshot struct {
	Configs   []SnapshotConfig   `json:"configs"`
	Flags     []SnapshotFlag     `json:"flags"`
	Overrides []SnapshotOverride `json:"overrides"`
}

type SnapshotConfig struct {
	ScopeName string          `json:"scope_name"`
	Name      string          `json:"name"`
	Value     json.RawMessage `json:"value"`
}

type SnapshotFlag struct {
	ID                int64  `json:"id"`
	ScopeName         string `json:"scope_name"`
	Name              string `json:"name"`
	Enabled           bool   `json:"enabled"`
	RolloutPercentage int16  `json:"rollout_percentage"`
}

type SnapshotOverride struct {
	KeyID   int64 `json:"key_id"`
	UserID  int64 `json:"user_id"`
	Enabled bool  `json:"enabled"`
}

type PageRequest struct {
	Cursor *int64
	Limit  int
}

type Page[T any] struct {
	Items      []T
	NextCursor *int64
}

type HistoryFilter struct {
	ResourceType *ResourceType
	ResourceID   *int64
	ScopeName    *string
	Page         PageRequest
}
