package server

import (
	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/handler"
	"go.uber.org/zap"
)

type Server struct {
	router *gin.Engine
	logger *zap.Logger
}

func NewServer(logger *zap.Logger, authHandler *handler.AuthHandler, jwtSecret string) *Server {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.Logger())

	api := r.Group("/v1")
	{
		api.POST("/signup", authHandler.SignUp)
		api.POST("/login", authHandler.Login)
		// protected := api.Group("", middleware.JWTAuth(jwtSecret))
		// {
		// 	protected.POST("/async-job", authHandler.TriggerAsyncJob)
		// }
	}

	return &Server{router: r, logger: logger}
}

func (s *Server) Run(port string) error {
	return s.router.Run(port)
}
