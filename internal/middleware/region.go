package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/service"
	"go.uber.org/zap"
)

// ContextRegionKey stores the resolved region object for downstream handlers.
const ContextRegionKey = "region"

// RegionEnforcer ensures that every request includes a valid region derived from
// the Host header. It resolves the region, verifies it is enabled, and attaches
// it to the Gin context for downstream handlers.
func RegionEnforcer(regionService *service.RegionService, logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		host := c.Request.Host
		if host == "" {
			logger.Warn("Region enforcement failed: missing host header")
			c.JSON(http.StatusBadRequest, gin.H{"error": "missing host header"})
			c.Abort()

			return
		}

		parts := strings.Split(host, ".")
		if len(parts) < 2 {
			logger.Warn("Region enforcement failed: host missing region segment", zap.String("host", host))
			c.JSON(http.StatusBadRequest, gin.H{"error": "region segment missing from host"})
			c.Abort()

			return
		}

		regionName := strings.ToLower(strings.TrimSpace(parts[0]))
		if regionName == "" {
			logger.Warn("Region enforcement failed: empty region segment", zap.String("host", host))
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid region segment"})
			c.Abort()

			return
		}

		region, err := regionService.ResolveByName(c.Request.Context(), regionName)
		if err != nil {
			switch {
			case errors.Is(err, domain.ErrRegionNotFound):
				logger.Warn("Region enforcement failed: region not found",
					zap.String("region", regionName))
				c.JSON(http.StatusNotFound, gin.H{"error": "region not found"})
			case errors.Is(err, domain.ErrRegionDisabled):
				logger.Warn("Region enforcement failed: region disabled",
					zap.String("region", regionName))
				c.JSON(http.StatusForbidden, gin.H{"error": "region disabled"})
			default:
				logger.Error("Region enforcement failed: resolve error",
					zap.String("region", regionName),
					zap.Error(err))
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve region"})
			}

			c.Abort()

			return
		}

		c.Set(ContextRegionKey, region)

		c.Next()
	}
}
