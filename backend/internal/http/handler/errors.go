// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"errors"
	"net/http"

	"ecommerce/internal/service"
	"github.com/gin-gonic/gin"
)

// apiError defines the standardized JSON structure for all API error responses.
// This ensures the frontend (React/Next.js) always receives a consistent format.
type apiError struct {
    Code    string `json:"code"`    // A machine-readable string code for the frontend to handle logic.
    Message string `json:"message"` // A human-readable description of the error.
}

// writeError evaluates the given internal service/business-layer error,
// maps it to the corresponding HTTP status code and a standardized apiError envelope,
// and serializes the result as JSON back to the client.
// It maps:
// - service.ErrValidation -> HTTP 400 Bad Request
// - service.ErrEmailAlreadyExists -> HTTP 409 Conflict
// - service.ErrInvalidCredentials -> HTTP 401 Unauthorized
// - service.ErrUnauthorized -> HTTP 401 Unauthorized
// - default -> HTTP 500 Internal Server Error (to hide database or server internals)
func writeError(c *gin.Context, err error) {

    // Default to 500 Internal Server Error to avoid leaking sensitive system details.
    status := http.StatusInternalServerError
    code := "INTERNAL_ERROR"
    msg := "something went wrong"

    // Switch through known domain errors to provide specific status codes and messages.
    switch {
    // ErrValidation indicates the user's input (email, password, etc.) was syntactically incorrect.
    case errors.Is(err, service.ErrValidation):
        status = http.StatusBadRequest
        code = "VALIDATION_ERROR"
        msg = "invalid input"

    // ErrEmailAlreadyExists prevents duplicate accounts in the database.
    case errors.Is(err, service.ErrEmailAlreadyExists):
        status = http.StatusConflict
        code = "EMAIL_ALREADY_EXISTS"
        msg = "email already exists"

    // ErrInvalidCredentials handles failed login attempts (e.g., wrong password).
    case errors.Is(err, service.ErrInvalidCredentials):
        status = http.StatusUnauthorized
        code = "INVALID_CREDENTIALS"
        msg = "invalid credentials"

    // ErrUnauthorized handles missing or invalid JWT tokens.
    case errors.Is(err, service.ErrUnauthorized):
        status = http.StatusUnauthorized
        code = "UNAUTHORIZED"
        msg = "unauthorized"
    }

    // Send the JSON response to the client. Using a map (gin.H) allows for a clean "error" wrapper.
    c.JSON(status, gin.H{"error": apiError{Code: code, Message: msg}})
}