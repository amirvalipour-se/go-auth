package session

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	domainSession "go-auth/internal/domain/session"
	"go-auth/internal/repository"

	"github.com/redis/go-redis/v9"
)

type Repository struct {
	rds *redis.Client
}

func New(rds *redis.Client) repository.SessionRepository {
	return &Repository{rds: rds}
}

func key(uid, sid string) string {
	return fmt.Sprintf("session:%s:%s", uid, sid)
}

func pattern(uid string) string {
	return fmt.Sprintf("session:%s:*", uid)
}

func (r *Repository) Save(ctx context.Context, s domainSession.Session) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return r.rds.Set(ctx, key(s.UserID, s.ID), data, 24*time.Hour).Err()
}

func (r *Repository) Find(ctx context.Context, id, uid string) (*domainSession.Session, error) {
	val, err := r.rds.Get(ctx, key(uid, id)).Bytes()
	if err != nil {
		return nil, err
	}
	var s domainSession.Session
	if err := json.Unmarshal(val, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) Delete(ctx context.Context, uid, id string) error {
	return r.rds.Del(ctx, key(uid, id)).Err()
}

func (r *Repository) DeleteByUserID(ctx context.Context, uid string) error {
	keys, err := r.rds.Keys(ctx, pattern(uid)).Result()
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		return r.rds.Del(ctx, keys...).Err()
	}
	return nil
}

func (r *Repository) ListByUserID(ctx context.Context, uid string) ([]domainSession.Session, error) {
	keys, err := r.rds.Keys(ctx, pattern(uid)).Result()
	if err != nil {
		return nil, err
	}
	var sessions []domainSession.Session
	for _, k := range keys {
		val, err := r.rds.Get(ctx, k).Bytes()
		if err != nil {
			continue
		}
		var s domainSession.Session
		if err := json.Unmarshal(val, &s); err != nil {
			continue
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

func (r *Repository) Revoke(ctx context.Context, uid, id string) error {
	s, err := r.Find(ctx, id, uid)
	if err != nil {
		return err
	}
	now := time.Now()
	s.RevokedAt = &now
	data, _ := json.Marshal(s)
	return r.rds.Set(ctx, key(uid, id), data, 24*time.Hour).Err()
}

func (r *Repository) RevokeAllByUserID(ctx context.Context, uid string) error {
	keys, err := r.rds.Keys(ctx, pattern(uid)).Result()
	if err != nil {
		return err
	}
	now := time.Now()
	for _, k := range keys {
		val, err := r.rds.Get(ctx, k).Bytes()
		if err != nil {
			continue
		}
		var s domainSession.Session
		if err := json.Unmarshal(val, &s); err != nil {
			continue
		}
		s.RevokedAt = &now
		data, _ := json.Marshal(s)
		r.rds.Set(ctx, k, data, 24*time.Hour)
	}
	return nil
}
