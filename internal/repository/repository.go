package repository

import (
	"context"

	domainSession "go-auth/internal/domain/session"
	domainUser "go-auth/internal/domain/user"
)

type UserRepository interface {
	Create(ctx context.Context, user domainUser.User) error
	GetByID(ctx context.Context, id string) (*domainUser.User, error)
	GetByPhone(ctx context.Context, phone string) (*domainUser.User, error)
}

type SessionRepository interface {
	Save(ctx context.Context, session domainSession.Session) error
	Find(ctx context.Context, id, uid string) (*domainSession.Session, error)
	Delete(ctx context.Context, uid, id string) error
	DeleteByUserID(ctx context.Context, uid string) error
	ListByUserID(ctx context.Context, uid string) ([]domainSession.Session, error)
	Revoke(ctx context.Context, uid, id string) error
	RevokeAllByUserID(ctx context.Context, uid string) error
}
