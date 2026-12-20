package onlineconf

import (
	"bytes"
	"encoding/json"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
)

type key struct {
	scope, name string
}

type flag struct {
	id      int64
	enabled bool
	rollout int16
}

type overrideKey struct {
	flagID, userID int64
}

type Snapshot struct {
	configs   map[key]json.RawMessage
	integers  map[key]int
	flags     map[key]flag
	overrides map[overrideKey]bool
}

type keyResponse struct {
	ScopeName string `json:"scope_name"`
	Name      string `json:"name"`
}

type configResponse struct {
	keyResponse
	Value json.RawMessage `json:"value"`
}

type flagResponse struct {
	keyResponse
	ID      int64  `json:"id"`
	Enabled *bool  `json:"enabled"`
	Rollout *int16 `json:"rollout_percentage"`
}

type overrideResponse struct {
	KeyID   int64 `json:"key_id"`
	UserID  int64 `json:"user_id"`
	Enabled *bool `json:"enabled"`
}

type snapshotResponse struct {
	Configs   []configResponse   `json:"configs"`
	Flags     []flagResponse     `json:"flags"`
	Overrides []overrideResponse `json:"overrides"`
}

func (s Snapshot) JSON(scope, name string) (json.RawMessage, bool) {
	value, ok := s.configs[key{scope, name}]
	return bytes.Clone(value), ok
}

func (s Snapshot) Int(scope, name string, fallback int) int {
	if value, ok := s.integers[key{scope, name}]; ok {
		return value
	}
	return fallback
}

func (s Snapshot) Bool(scope, name string, fallback bool) bool {
	return configValue(s, scope, name, fallback)
}

func (s Snapshot) String(scope, name, fallback string) string {
	return configValue(s, scope, name, fallback)
}

func configValue[T bool | string](s Snapshot, scope, name string, fallback T) T {
	raw := s.configs[key{scope, name}]
	if raw == nil {
		return fallback
	}
	var value *T
	if err := jsoncodec.Unmarshal(raw, &value); err != nil || value == nil {
		return fallback
	}
	return *value
}

func (s Snapshot) Evaluate(scope, name string, userID int64) (Evaluation, bool) {
	f, ok := s.flags[key{scope, name}]
	if !ok {
		return Evaluation{}, false
	}
	var override *bool
	if value, exists := s.overrides[overrideKey{f.id, userID}]; exists {
		override = &value
	}
	return Evaluate(f.id, userID, f.enabled, f.rollout, override), true
}

func (s Snapshot) Enabled(scope, name string, userID int64, fallback bool) bool {
	result, exists := s.Evaluate(scope, name, userID)
	if !exists {
		return fallback
	}
	return result.Enabled
}
