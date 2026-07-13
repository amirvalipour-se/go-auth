package service

import (
	"context"
	"errors"

	"go-auth/internal/domain/auth"
	"go-auth/internal/domain/user"
	"go-auth/internal/repository"

	"github.com/google/uuid"
)

type UserService struct {
	userRepo repository.UserRepository
}

func NewUserService(userRepo repository.UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func (s *UserService) Register(ctx context.Context, name, phone, password string) (*user.User, error) {
	if name == "" || phone == "" || password == "" {
		return nil, errors.New("missing required fields")
	}

	existing, _ := s.userRepo.GetByPhone(ctx, phone)
	if existing != nil {
		return nil, errors.New("user already exists")
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}

	u := user.User{
		ID:           uuid.New().String(),
		Name:         name,
		Phone:        phone,
		PasswordHash: hash,
	}

	if err := s.userRepo.Create(ctx, u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *UserService) Login(ctx context.Context, phone, password string) (*user.User, error) {
	u, err := s.userRepo.GetByPhone(ctx, phone)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	if !auth.VerifyPassword(u.PasswordHash, password) {
		return nil, errors.New("invalid credentials")
	}

	return u, nil
}

func (s *UserService) GetByID(ctx context.Context, id string) (*user.User, error) {
	return s.userRepo.GetByID(ctx, id)
}
