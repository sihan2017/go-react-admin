package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Code identifies a machine-readable error category.
type Code string

const (
	CodeUnauthorized    Code = "UNAUTHORIZED"
	CodeForbidden       Code = "FORBIDDEN"
	CodeNotFound        Code = "NOT_FOUND"
	CodeConflict        Code = "CONFLICT"
	CodeValidation      Code = "VALIDATION_ERROR"
	CodeSafetyThreshold Code = "SAFETY_THRESHOLD_EXCEEDED"
	CodeTooManyRequests Code = "TOO_MANY_REQUESTS"
	CodeBadRequest      Code = "BAD_REQUEST"
	CodeInternal        Code = "INTERNAL_ERROR"
)

// AppError represents a domain or application error with HTTP status mapping.
type AppError struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
	Detail  any    `json:"detail,omitempty"`
	Cause   error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Cause
}

func New(code Code, status int, msg string) *AppError {
	return &AppError{Code: code, Status: status, Message: msg}
}

func Wrap(code Code, status int, msg string, err error) *AppError {
	return &AppError{Code: code, Status: status, Message: msg, Cause: err}
}

func (e *AppError) WithDetail(detail any) *AppError {
	cp := *e
	cp.Detail = detail
	return &cp
}

func Unauthorized(msg string) *AppError {
	return New(CodeUnauthorized, http.StatusUnauthorized, msg)
}

func Forbidden(msg string) *AppError {
	return New(CodeForbidden, http.StatusForbidden, msg)
}

func NotFound(msg string) *AppError {
	return New(CodeNotFound, http.StatusNotFound, msg)
}

func Conflict(msg string) *AppError {
	return New(CodeConflict, http.StatusConflict, msg)
}

func Validation(msg string) *AppError {
	return New(CodeValidation, http.StatusUnprocessableEntity, msg)
}

func BadRequest(msg string) *AppError {
	return New(CodeBadRequest, http.StatusBadRequest, msg)
}

func SafetyThreshold(msg string, detail any) *AppError {
	return New(CodeSafetyThreshold, http.StatusConflict, msg).WithDetail(detail)
}

func TooManyRequests(msg string) *AppError {
	return New(CodeTooManyRequests, http.StatusTooManyRequests, msg)
}

func Internal(msg string, err error) *AppError {
	return Wrap(CodeInternal, http.StatusInternalServerError, msg, err)
}

// From extracts an AppError from err or wraps unknown errors as Internal.
func From(err error) *AppError {
	if err == nil {
		return nil
	}
	var ae *AppError
	if errors.As(err, &ae) {
		return ae
	}
	return Internal("internal server error", err)
}
