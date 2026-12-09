// Package errs holds the only errors that cross layer boundaries.
package errs

import "errors"

// ErrNotFound means the row or screen does not exist. HTTP maps it to 404.
var ErrNotFound = errors.New("not found")

// ErrForbidden means the caller lacks permission to even see the resource.
// HTTP maps it to 403.
var ErrForbidden = errors.New("forbidden")
