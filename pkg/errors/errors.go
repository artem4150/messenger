package errors

import (
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Code string

const (
	CodeUnauthorized Code = "UNAUTHORIZED"
	CodeForbidden    Code = "FORBIDDEN"
	CodeNotFound     Code = "NOT_FOUND"
	CodeInvalid      Code = "INVALID"
	CodeInternal     Code = "INTERNAL"
)

type Error struct {
	Code    Code
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
}

func Wrap(code Code, msg string, err error) *Error {
	return &Error{Code: code, Message: msg, Err: err}
}

func WithCode(err error, code Code, msg string) *Error {
	if err == nil {
		return &Error{Code: code, Message: msg}
	}
	return &Error{Code: code, Message: msg, Err: err}
}

func CodeFromError(err error) Code {
	if err == nil {
		return ""
	}
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	return CodeInternal
}

func ToStatus(err error) error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		switch e.Code {
		case CodeUnauthorized:
			return status.Error(codes.Unauthenticated, e.Message)
		case CodeForbidden:
			return status.Error(codes.PermissionDenied, e.Message)
		case CodeNotFound:
			return status.Error(codes.NotFound, e.Message)
		case CodeInvalid:
			return status.Error(codes.InvalidArgument, e.Message)
		default:
			return status.Error(codes.Internal, e.Message)
		}
	}
	return status.Error(codes.Internal, err.Error())
}
