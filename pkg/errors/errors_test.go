package errors

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestToStatus(t *testing.T) {
	err := WithCode(nil, CodeNotFound, "missing")
	st := ToStatus(err)
	parsed, ok := status.FromError(st)
	if !ok {
		t.Fatalf("expected grpc status")
	}
	if parsed.Code() != codes.NotFound {
		t.Fatalf("expected %v, got %v", codes.NotFound, parsed.Code())
	}
	if parsed.Message() != "missing" {
		t.Fatalf("unexpected message: %s", parsed.Message())
	}
}

func TestCodeFromError(t *testing.T) {
	err := Wrap(CodeUnauthorized, "nope", nil)
	if CodeFromError(err) != CodeUnauthorized {
		t.Fatalf("unexpected code")
	}
}
