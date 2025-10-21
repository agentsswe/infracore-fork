package handler

import (
	"errors"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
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
