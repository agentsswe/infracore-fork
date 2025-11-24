package handler

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/infradohq/infracore/internal/domain"
	"github.com/infradohq/infracore/internal/middleware"
)

var (
	errRegionMissing = errors.New("region context missing")
	errRegionInvalid = errors.New("invalid region context")
	errUserMissing   = errors.New("user context missing")
	errUserInvalid   = errors.New("invalid user context")
	errParamMissing  = errors.New("param missing")
	errParamInvalid  = errors.New("param invalid")
)

type ParamError struct {
	Name  string
	Value string
	Err   error
}

func (e *ParamError) Error() string {
	if e == nil {
		return ""
	}

	if e.Value == "" {
		return fmt.Sprintf("parameter %q: %v", e.Name, e.Err)
	}

	return fmt.Sprintf("parameter %q with value %q: %v", e.Name, e.Value, e.Err)
}

func (e *ParamError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

func getRegionFromContext(c *gin.Context) (*domain.Region, error) {
	regionVal, exists := c.Get(middleware.ContextRegionKey)
	if !exists {
		return nil, errRegionMissing
	}

	region, ok := regionVal.(*domain.Region)
	if !ok || region == nil {
		return nil, errRegionInvalid
	}

	return region, nil
}

func getUserUUIDFromContext(c *gin.Context) (uuid.UUID, error) {
	userUUIDVal, exists := c.Get(middleware.ContextUserUUIDKey)
	if !exists {
		return uuid.Nil, errUserMissing
	}

	userUUID, ok := userUUIDVal.(uuid.UUID)
	if !ok {
		return uuid.Nil, errUserInvalid
	}

	return userUUID, nil
}

func getUUIDParam(c *gin.Context, name string) (uuid.UUID, error) {
	raw := strings.TrimSpace(c.Param(name))
	if raw == "" {
		return uuid.Nil, &ParamError{
			Name:  name,
			Value: raw,
			Err:   errParamMissing,
		}
	}

	parsed, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, &ParamError{
			Name:  name,
			Value: raw,
			Err:   errParamInvalid,
		}
	}

	return parsed, nil
}

func getStringParam(c *gin.Context, name string) (string, error) {
	raw := strings.TrimSpace(c.Param(name))
	if raw == "" {
		return "", &ParamError{
			Name:  name,
			Value: raw,
			Err:   errParamMissing,
		}
	}

	return raw, nil
}
