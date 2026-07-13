package service

import (
	"context"
	"errors"
	"time"

	"go-auth/internal/domain/auth"
	"go-auth/internal/domain/session"
	"go-auth/internal/repository"

	"github.com/google/uuid"
)

type SessionService struct {
	sessionRepo repository.SessionRepository
	jwt         *auth.JWTManager
}

func NewSessionService(sessionRepo repository.SessionRepository, jwt *auth.JWTManager) *SessionService {
	return &SessionService{
		sessionRepo: sessionRepo,
		jwt:         jwt,
	}
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type SessionInfo struct {
	ID        string     `json:"id"`
	Device    string     `json:"device"`
	IP        string     `json:"ip"`
	UserAgent string     `json:"user_agent"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

func (s *SessionService) Create(ctx context.Context, userID, ip, userAgent string) (*TokenPair, error) {
	sid := uuid.New().String()

	refreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	sess := session.Session{
		ID:               sid,
		UserID:           userID,
		RefreshTokenHash: auth.HashRefreshToken(refreshToken),
		IP:               ip,
		UserAgent:        userAgent,
		CreatedAt:        time.Now(),
		ExpiresAt:        time.Now().Add(24 * time.Hour),
	}

	if err := s.sessionRepo.Save(ctx, sess); err != nil {
		return nil, err
	}

	accessToken, err := s.jwt.GenerateAccessToken(sid, userID)
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

func (s *SessionService) Refresh(ctx context.Context, sid, userID, refreshToken, ip, userAgent string) (*TokenPair, error) {
	sess, err := s.sessionRepo.Find(ctx, sid, userID)
	if err != nil {
		return nil, errors.New("session not found")
	}

	if sess.RevokedAt != nil {
		return nil, errors.New("session revoked")
	}

	if time.Now().After(sess.ExpiresAt) {
		return nil, errors.New("session expired")
	}

	if auth.HashRefreshToken(refreshToken) != sess.RefreshTokenHash {
		return nil, errors.New("invalid refresh token")
	}

	newRefreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	sess.RefreshTokenHash = auth.HashRefreshToken(newRefreshToken)
	sess.IP = ip
	sess.UserAgent = userAgent
	if err := s.sessionRepo.Save(ctx, *sess); err != nil {
		return nil, err
	}

	accessToken, err := s.jwt.GenerateAccessToken(sid, userID)
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *SessionService) Revoke(ctx context.Context, userID, sessionID string) error {
	return s.sessionRepo.Revoke(ctx, userID, sessionID)
}

func (s *SessionService) RevokeAll(ctx context.Context, userID string) error {
	return s.sessionRepo.RevokeAllByUserID(ctx, userID)
}

func (s *SessionService) List(ctx context.Context, userID string) ([]SessionInfo, error) {
	sessions, err := s.sessionRepo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	var result []SessionInfo
	for _, sess := range sessions {
		result = append(result, SessionInfo{
			ID:        sess.ID,
			Device:    sess.Device,
			IP:        sess.IP,
			UserAgent: sess.UserAgent,
			CreatedAt: sess.CreatedAt,
			ExpiresAt: sess.ExpiresAt,
			RevokedAt: sess.RevokedAt,
		})
	}
	return result, nil
}

func (s *SessionService) Delete(ctx context.Context, userID, sessionID string) error {
	return s.sessionRepo.Delete(ctx, userID, sessionID)
}
