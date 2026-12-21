package kura

import (
	"errors"

	"github.com/mojura/backend"
)

// ErrBulkWriteOnly is returned when a read, delete, or cursor operation is
// invoked inside Backend.BulkReplace or Backend.BulkReplaceWithOptions.
var ErrBulkWriteOnly = errors.New("operation not supported during bulk replace")

var (
	_ backend.Initializer = (*Initializer)(nil)
	_ backend.Backend     = (*Backend)(nil)
	_ backend.Transaction = (*Transaction)(nil)
	_ backend.Bucket      = (*Bucket)(nil)
	_ backend.Transaction = (*bulkTransaction)(nil)
	_ backend.Bucket      = (*bulkBucket)(nil)
	_ backend.Cursor      = entryCursor{}
	_ backend.Cursor      = bucketCursor{}
	_ backend.Cursor      = emptyCursor{}
)
