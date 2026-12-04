package sqlhooks

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

var (
	oops     = errors.New("oops")
	oopsHook = &testHooks{
		before: func(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
			return ctx, oops
		},
		after: func(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
			return ctx, oops
		},
		onError: func(ctx context.Context, err error, query string, args ...interface{}) error {
			return oops
		},
	}
	okHook = &testHooks{
		before: func(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
			return ctx, nil
		},
		after: func(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
			return ctx, nil
		},
		onError: func(ctx context.Context, err error, query string, args ...interface{}) error {
			return nil
		},
	}
)

func TestCompose(t *testing.T) {
	for _, it := range []struct {
		name  string
		hooks Hooks
		want  error
	}{
		{"happy case", Compose(okHook, okHook), nil},
		{"no hooks", Compose(), nil},
		{"multiple errors", Compose(oopsHook, okHook, oopsHook), MultipleErrors([]error{oops, oops})},
		{"single error", Compose(okHook, oopsHook, okHook), oops},
	} {
		t.Run(it.name, func(t *testing.T) {
			t.Run("Before", func(t *testing.T) {
				_, got := it.hooks.Before(context.Background(), "query")
				if !reflect.DeepEqual(it.want, got) {
					t.Errorf("unexpected error. want: %q, got: %q", it.want, got)
				}
			})
			t.Run("After", func(t *testing.T) {
				_, got := it.hooks.After(context.Background(), "query")
				if !reflect.DeepEqual(it.want, got) {
					t.Errorf("unexpected error. want: %q, got: %q", it.want, got)
				}
			})
			t.Run("OnError", func(t *testing.T) {
				cause := errors.New("crikey")
				want := it.want
				if want == nil {
					want = cause
				}
				got := it.hooks.(OnErrorer).OnError(context.Background(), cause, "query")
				if !reflect.DeepEqual(want, got) {
					t.Errorf("unexpected error. want: %q, got: %q", want, got)
				}
			})
		})
	}
}

// uncomparableError mimics errors such as mssql.Error: a struct passed by
// value that holds a slice, so comparing two of them with == panics.
type uncomparableError struct {
	All []string
}

func (e uncomparableError) Error() string { return "uncomparable" }

// Regression test for https://github.com/qustavo/sqlhooks/issues/56
func TestComposeOnErrorUncomparableCause(t *testing.T) {
	passthrough := &testHooks{
		onError: func(_ context.Context, err error, _ string, _ ...interface{}) error {
			return err
		},
	}
	cause := uncomparableError{All: []string{"a", "b"}}

	for _, it := range []struct {
		name  string
		hooks Hooks
		want  error
	}{
		{"single passthrough", Compose(passthrough, okHook), cause},
		// errors.Is can't match uncomparable errors against the cause, so
		// each passthrough counts as a hook error.
		{"multiple passthrough", Compose(passthrough, passthrough), MultipleErrors{cause, cause}},
	} {
		t.Run(it.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("OnError panicked: %v", r)
				}
			}()
			got := it.hooks.(OnErrorer).OnError(context.Background(), cause, "query")
			if !reflect.DeepEqual(it.want, got) {
				t.Errorf("unexpected error. want: %v, got: %v", it.want, got)
			}
		})
	}
}

// Compose matches hook errors against the cause with errors.Is, so an error
// that wraps the cause is not counted and the bare cause is returned.
func TestComposeOnErrorWrappedCause(t *testing.T) {
	wrapping := &testHooks{
		onError: func(_ context.Context, err error, _ string, _ ...interface{}) error {
			return fmt.Errorf("wrapped: %w", err)
		},
	}
	cause := errors.New("crikey")

	got := Compose(wrapping, okHook).(OnErrorer).OnError(context.Background(), cause, "query")
	if got != cause {
		t.Errorf("unexpected error. want: %v, got: %v", cause, got)
	}
}

func TestWrapErrors(t *testing.T) {
	var (
		err1 = errors.New("oops")
		err2 = errors.New("oops2")
	)
	for _, it := range []struct {
		name   string
		def    error
		errors []error
		want   error
	}{
		{"no errors", err1, nil, err1},
		{"single error", nil, []error{err1}, err1},
		{"multiple errors", nil, []error{err1, err2}, MultipleErrors([]error{err1, err2})},
	} {
		t.Run(it.name, func(t *testing.T) {
			if want, got := it.want, wrapErrors(it.def, it.errors); !reflect.DeepEqual(want, got) {
				t.Errorf("unexpected wrapping. want: %q, got %q", want, got)
			}
		})
	}
}
