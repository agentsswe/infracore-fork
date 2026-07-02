package handler

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/infradohq/infracore/internal/domain"
)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// APIError represents a sanitized error response with appropriate HTTP status code.
type APIError struct {
	Status  int
	Message string
}

// Generic error message for unexpected errors.
const internalServerErrorMessage = "an internal error occurred"

// SanitizeError converts an internal error to a safe API error response.
// It checks if the error matches any known domain errors and returns
// the appropriate sanitized message. For unknown errors, it returns
// a generic internal server error message to avoid leaking implementation details.
func SanitizeError(err error) APIError {
	if err == nil {
		panic("SanitizeError called with nil error")
	}

	switch {
	// Repository/domain errors
	case errors.Is(err, domain.ErrUserNotFound):
		return APIError{Status: http.StatusUnauthorized, Message: "invalid credentials"}
	case errors.Is(err, domain.ErrUserAlreadyExists):
		return APIError{Status: http.StatusConflict, Message: "user already exists"}
	case errors.Is(err, domain.ErrWorkspaceNotFound):
		return APIError{Status: http.StatusNotFound, Message: "workspace not found"}
	case errors.Is(err, domain.ErrForbidden):
		return APIError{Status: http.StatusForbidden, Message: "forbidden"}
	case errors.Is(err, domain.ErrRegionNotFound):
		return APIError{Status: http.StatusNotFound, Message: "region not found"}
	case errors.Is(err, domain.ErrRegionDisabled):
		return APIError{Status: http.StatusBadRequest, Message: "region is disabled"}
	case errors.Is(err, domain.ErrSeedClusterNotFound):
		return APIError{Status: http.StatusNotFound, Message: "seed cluster not found"}
	case errors.Is(err, domain.ErrClusterNotFound):
		return APIError{Status: http.StatusNotFound, Message: "cluster not found"}
	case errors.Is(err, domain.ErrClusterVersionNotFound):
		return APIError{Status: http.StatusNotFound, Message: "cluster version not found"}
	case errors.Is(err, domain.ErrClusterVersionUnavailable):
		return APIError{Status: http.StatusBadRequest, Message: "cluster version is unavailable"}
	case errors.Is(err, domain.ErrClusterPlanNotFound):
		return APIError{Status: http.StatusNotFound, Message: "cluster plan not found"}
	case errors.Is(err, domain.ErrRefreshTokenNotFound):
		return APIError{Status: http.StatusUnauthorized, Message: "invalid refresh token"}
	case errors.Is(err, domain.ErrRefreshTokenExpired):
		return APIError{Status: http.StatusUnauthorized, Message: "refresh token expired"}
	case errors.Is(err, domain.ErrInvalidCredentials):
		return APIError{Status: http.StatusUnauthorized, Message: "invalid credentials"}
	case errors.Is(err, domain.ErrNoAvailablePorts):
		return APIError{Status: http.StatusServiceUnavailable, Message: "no available ports"}
	case errors.Is(err, domain.ErrInvalidPodCIDR):
		return APIError{Status: http.StatusBadRequest, Message: "invalid pod CIDR"}
	case errors.Is(err, domain.ErrInvalidServiceCIDR):
		return APIError{Status: http.StatusBadRequest, Message: "invalid service CIDR"}
	case errors.Is(err, domain.ErrCIDRsOverlap):
		return APIError{Status: http.StatusBadRequest, Message: "pod and service CIDRs must not overlap"}

	// Scaling policy errors
	case errors.Is(err, domain.ErrScalingPolicyNotFound):
		return APIError{Status: http.StatusNotFound, Message: "scaling policy not found"}
	case errors.Is(err, domain.ErrScalingPolicyAlreadyExists):
		return APIError{Status: http.StatusConflict, Message: "scaling policy already exists"}

	// Placement errors
	case errors.Is(err, domain.ErrInsufficientCapacity):
		return APIError{Status: http.StatusServiceUnavailable, Message: "insufficient capacity"}
	case errors.Is(err, domain.ErrNoActiveSeeds):
		return APIError{Status: http.StatusServiceUnavailable, Message: "no active seeds available"}
	case errors.Is(err, domain.ErrPlacementFailed):
		return APIError{Status: http.StatusServiceUnavailable, Message: "placement failed"}
	case errors.Is(err, domain.ErrReconciliationFailed):
		return APIError{Status: http.StatusServiceUnavailable, Message: "reconciliation failed"}

	// CAPI errors
	case errors.Is(err, domain.ErrCAPIApplierNotConfigured):
		return APIError{Status: http.StatusServiceUnavailable, Message: "service temporarily unavailable"}
	case errors.Is(err, domain.ErrNoWorkloadResources):
		return APIError{Status: http.StatusInternalServerError, Message: "failed to generate cluster resources"}

	default:
		// Return generic error for unknown errors to avoid leaking internal details
		return APIError{Status: http.StatusInternalServerError, Message: internalServerErrorMessage}
	}
}

func SanitizeValidationErrors(err error, obj any) []ValidationError {
	var validationErrors []ValidationError

	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		t := reflect.TypeOf(obj)
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}

		for _, e := range ve {
			// Get JSON tag instead of struct field name
			field, _ := t.FieldByName(e.StructField())
			jsonTag := field.Tag.Get("json")

			if jsonTag == "" {
				jsonTag = strings.ToLower(e.Field())
			} else {
				// strip `,omitempty` etc
				jsonTag = strings.Split(jsonTag, ",")[0]
			}

			message := getValidationMessage(jsonTag, e.Tag(), e.Param())
			validationErrors = append(validationErrors, ValidationError{
				Field:   jsonTag,
				Message: message,
			})
		}
	}

	return validationErrors
}

func getValidationMessage(field, tag, param string) string {
	switch tag {
	case "required":
		return field + " is required"
	case "email":
		return field + " must be a valid email address"
	case "alphanum":
		return field + " must contain only alphanumeric characters"
	case "max":
		return field + " must not exceed " + param + " characters"
	case "min":
		return field + " must be at least " + param + " characters"
	default:
		return field + " is invalid"
	}
}
