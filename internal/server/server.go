package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/handler"
	"github.com/infradohq/infracore/internal/middleware"
	"github.com/infradohq/infracore/internal/service"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"

	_ "github.com/infradohq/infracore/docs" // Import generated swagger docs
)

type Server struct {
	router *gin.Engine
	logger *zap.Logger
	http   *http.Server
}

func NewServer(
	logger *zap.Logger,
	authHandler *handler.AuthHandler,
	userHandler *handler.UserHandler,
	workspaceHandler *handler.WorkspaceHandler,
	regionHandler *handler.RegionHandler,
	clusterHandler *handler.ClusterHandler,
	planHandler *handler.PlanHandler,
	clusterVersionHandler *handler.ClusterVersionHandler,
	scalingPolicyHandler *handler.ScalingPolicyHandler,
	regionService *service.RegionService,
	cfg *config.Config,
) *Server {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(gin.Recovery())

	// CORS middleware
	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORS.AllowOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	r.Use(requestid.New(requestid.WithHandler(func(c *gin.Context, requestID string) {
		c.Set("request_id", requestID)
	})))
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		Formatter: func(param gin.LogFormatterParams) string {
			requestID, ok := param.Keys["request_id"].(string)
			if !ok {
				requestID = ""
			}

			logger.Info("HTTP request",
				zap.String("method", param.Method),
				zap.String("path", param.Path),
				zap.Int("status", param.StatusCode),
				zap.String("client_ip", param.ClientIP),
				zap.String("request_id", requestID),
				zap.Duration("latency", param.Latency),
				zap.String("error", param.ErrorMessage))

			return ""
		},
	}))

	// Readiness endpoint
	r.GET("/readyz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	// Swagger documentation endpoint
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	api := r.Group("/v1")
	{
		// Public routes (no middleware)
		api.POST("/signup", authHandler.SignUp)
		api.POST("/login", authHandler.Login)

		// Protected routes (JWT only, no region enforcement)
		protected := api.Group("", middleware.JWTAuth(cfg.JWT.Secret))
		{
			protected.POST("/refresh-token", authHandler.RefreshToken)
			protected.GET("/user", userHandler.GetSelf)
			protected.GET("/workspaces", workspaceHandler.ListWorkspaces)
			protected.POST("/workspaces", workspaceHandler.CreateWorkspace)
			protected.GET("/regions", regionHandler.ListRegions)

			// Protected + Region-based routes (both middlewares)
			protectedRegion := protected.Group("", middleware.RegionEnforcer(regionService, logger))
			{
				protectedRegion.GET("/cluster/plans", planHandler.ListPlans)
				protectedRegion.GET("/cluster/versions", clusterVersionHandler.ListVersions)
				protectedRegion.POST("/workspaces/:workspace_uuid/clusters", clusterHandler.CreateCluster)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters/:uuid", clusterHandler.GetCluster)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters", clusterHandler.ListClusters)
				protectedRegion.DELETE("/workspaces/:workspace_uuid/clusters/:uuid", clusterHandler.DeleteCluster)
				protectedRegion.POST("/workspaces/:workspace_uuid/clusters/:uuid/join-token", clusterHandler.CreateJoinToken)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters/:uuid/join-token/:token_name", clusterHandler.GetJoinToken)
				protectedRegion.DELETE("/workspaces/:workspace_uuid/clusters/:uuid/join-token/:token_name", clusterHandler.DeleteJoinToken)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters/:uuid/join-tokens", clusterHandler.ListJoinTokens)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters/:uuid/kubeconfig", clusterHandler.DownloadKubeconfig)
				protectedRegion.GET("/workspaces/:workspace_uuid/clusters/:uuid/nodes", clusterHandler.ListNodes)
			protectedRegion.POST("/workspaces/:workspace_uuid/scaling-policies", scalingPolicyHandler.CreateScalingPolicy)
			protectedRegion.GET("/workspaces/:workspace_uuid/scaling-policies", scalingPolicyHandler.ListScalingPolicies)
			protectedRegion.GET("/workspaces/:workspace_uuid/scaling-policies/:uuid", scalingPolicyHandler.GetScalingPolicy)
			protectedRegion.PUT("/workspaces/:workspace_uuid/scaling-policies/:uuid", scalingPolicyHandler.UpdateScalingPolicy)
			protectedRegion.DELETE("/workspaces/:workspace_uuid/scaling-policies/:uuid", scalingPolicyHandler.DeleteScalingPolicy)
			protectedRegion.POST("/workspaces/:workspace_uuid/scaling-policies/:uuid/evaluate", scalingPolicyHandler.EvaluateScalingPolicy)
			}
		}
	}

	// Wrap gin.Engine into http.Server
	srv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	return &Server{router: r, logger: logger, http: srv}
}

// Run starts the HTTP server (non-blocking, so use in goroutine).
func (s *Server) Run() error {
	return s.http.ListenAndServe()
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}
