package httpserver

import (
	"net/http"
	"strings"

	"wordRandomCheck/backend/internal/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Server struct {
	cfg config.Config
	db  *gorm.DB
}

func NewRouter(cfg config.Config, database *gorm.DB) *gin.Engine {
	s := &Server{cfg: cfg, db: database}

	r := gin.Default()

	allowedOrigins := map[string]bool{cfg.FrontendOrigin: true}
	for _, o := range cfg.ExtraOrigins {
		allowedOrigins[o] = true
	}

	r.Use(cors.New(cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type"},
		AllowCredentials: true,
		MaxAge:           86400,
		AllowOriginFunc: func(origin string) bool {
			if allowedOrigins[origin] {
				return true
			}
			return strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:")
		},
	}))

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	api := r.Group("/api")
	{
		api.POST("/auth/register", s.handleRegister)
		api.POST("/auth/login", s.handleLogin)
		api.POST("/auth/logout", s.handleLogout)
		api.GET("/me", s.authRequired(), s.handleMe)

		api.GET("/vocab-sets", s.authRequired(), s.handleListVocabSets)
		api.POST("/vocab-sets", s.authRequired(), s.handleCreateVocabSet)
		api.GET("/vocab-sets/:id", s.authRequired(), s.handleGetVocabSet)

		api.POST("/imports", s.authRequired(), s.handleCreateImport)
		api.GET("/imports/:id/candidates", s.authRequired(), s.handleListImportCandidates)
		api.POST("/imports/:id/confirm", s.authRequired(), s.handleConfirmImport)

		api.POST("/practice-sessions", s.authRequired(), s.handleCreatePracticeSession)
		api.GET("/practice-sessions/:id", s.authRequired(), s.handleGetPracticeSession)
		api.POST("/practice-sessions/:id/answers", s.authRequired(), s.handleSubmitPracticeAnswer)
		api.GET("/practice-sessions/:id/result", s.authRequired(), s.handlePracticeResult)
	}

	return r
}

