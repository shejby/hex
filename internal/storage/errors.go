package storage

import "errors"

var (
	ErrNotFound      = errors.New("record not found")
	ErrInvalidFilter = errors.New("invalid workout date filter")
)
