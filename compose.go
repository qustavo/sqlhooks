package sqlhooks

import (
	"context"
	"errors"
	"fmt"
)

// Compose allows for composing multiple Hooks into one.
// It runs every callback on every hook in argument order,
// even if previous hooks return an error.
// If multiple hooks return errors, the error return value will be
// MultipleErrors, which allows for introspecting the errors if necessary.
// OnError errors that match the original cause according to errors.Is
// (including errors wrapping it) are not counted as hook errors.
func Compose(hooks ...Hooks) Hooks {
	return composed(hooks)
}

type composed []Hooks

func (c composed) Before(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
	var errs []error
	for _, hook := range c {
		c, err := hook.Before(ctx, query, args...)
		if err != nil {
			errs = append(errs, err)
		}
		if c != nil {
			ctx = c
		}
	}
	return ctx, wrapErrors(nil, errs)
}

func (c composed) After(ctx context.Context, query string, args ...interface{}) (context.Context, error) {
	var errs []error
	for _, hook := range c {
		var err error
		c, err := hook.After(ctx, query, args...)
		if err != nil {
			errs = append(errs, err)
		}
		if c != nil {
			ctx = c
		}
	}
	return ctx, wrapErrors(nil, errs)
}

func (c composed) OnError(ctx context.Context, cause error, query string, args ...interface{}) error {
	var errs []error
	for _, hook := range c {
		if onErrorer, ok := hook.(OnErrorer); ok {
			// errors.Is, unlike ==, does not panic on uncomparable error
			// types such as mssql.Error (a struct holding a slice).
			if err := onErrorer.OnError(ctx, cause, query, args...); err != nil && !errors.Is(err, cause) {
				errs = append(errs, err)
			}
		}
	}
	return wrapErrors(cause, errs)
}

func wrapErrors(def error, errs []error) error {
	switch len(errs) {
	case 0:
		return def
	case 1:
		return errs[0]
	default:
		return MultipleErrors(errs)
	}
}

// MultipleErrors is an error that contains multiple errors.
type MultipleErrors []error

func (m MultipleErrors) Error() string {
	return fmt.Sprint("multiple errors:", []error(m))
}
