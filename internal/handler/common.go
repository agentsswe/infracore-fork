package handler

// ErrorResponse is returned when an API request fails.
type ErrorResponse struct {
	Error string `example:"something went wrong" json:"error"`
}

// MessageResponse is returned for simple success messages.
type MessageResponse struct {
	Message string `example:"operation completed successfully" json:"message"`
}

// SwaggerValidationError represents a single field validation error.
type SwaggerValidationError struct {
	Field   string `example:"email"                         json:"field"`
	Message string `example:"must be a valid email address" json:"message"`
}

// ValidationErrorsResponse is returned when request validation fails.
type ValidationErrorsResponse struct {
	Errors []SwaggerValidationError `json:"errors"`
}

// toSwaggerValidationErrors converts internal ValidationError slice to SwaggerValidationError slice.
func toSwaggerValidationErrors(errs []ValidationError) []SwaggerValidationError {
	result := make([]SwaggerValidationError, len(errs))
	for i, e := range errs {
		result[i] = SwaggerValidationError(e)
	}

	return result
}
