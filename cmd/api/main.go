package main

import (
	"log"
	"net/http"

	"go-auth/adapter/postgres"
	"go-auth/adapter/redis"
	"go-auth/config"
	"go-auth/internal/controller"
	"go-auth/internal/domain/auth"
	"go-auth/internal/domain/user"
	goMiddleware "go-auth/internal/middleware"
	sessionRepo "go-auth/internal/repository/session"
	userRepo "go-auth/internal/repository/user"
	"go-auth/internal/service"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg := config.Load()

	db, err := postgres.Connect(&cfg.DB)
	if err != nil {
		log.Fatal(err)
	}

	if err := db.AutoMigrate(&user.User{}); err != nil {
		log.Fatal("failed to migrate:", err)
	}

	rds := redis.Connect(&cfg.Redis)

	userRepository := userRepo.New(db)
	sessionRepository := sessionRepo.New(rds)

	jwt := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.AccessTokenTTL, cfg.JWT.RefreshTokenTTL)

	userService := service.NewUserService(userRepository)
	sessionService := service.NewSessionService(sessionRepository, jwt)

	userCtrl := controller.NewUserController(userService, sessionService)
	sessionCtrl := controller.NewSessionController(sessionService)

	authMiddleware := goMiddleware.Auth(jwt, sessionRepository)

	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)

	r.Post("/register", userCtrl.Register)
	r.Post("/login", userCtrl.Login)

	r.Group(func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/me", userCtrl.GetMe)
		r.Post("/refresh", sessionCtrl.Refresh)
		r.Post("/logout", sessionCtrl.Logout)
		r.Post("/logout-all", sessionCtrl.LogoutAll)
		r.Get("/sessions", sessionCtrl.List)
		r.Delete("/sessions/{id}", sessionCtrl.Delete)
	})

	log.Println("Server running on :3000")
	log.Fatal(http.ListenAndServe(":3000", r))
}
