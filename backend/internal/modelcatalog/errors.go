package modelcatalog

import (
	"errors"
	"fmt"
)

type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	HTTP      int    `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Code + ": " + e.Message
}

func E(httpStatus int, code, msg string, retryable bool) *Error {
	return &Error{Code: code, Message: msg, Retryable: retryable, HTTP: httpStatus}
}

func BadRequest(msg string) *Error { return E(400, "invalid_argument", msg, false) }
func NotFound(msg string) *Error   { return E(404, "not_found", msg, false) }
func Conflict(code, msg string) *Error {
	if code == "" {
		code = "conflict"
	}
	return E(409, code, msg, false)
}
func Unprocessable(code, msg string) *Error {
	if code == "" {
		code = "unprocessable"
	}
	return E(422, code, msg, false)
}

func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return E(500, "internal", err.Error(), true)
}

func Errorf(httpStatus int, code, format string, args ...any) *Error {
	return E(httpStatus, code, fmt.Sprintf(format, args...), false)
}
