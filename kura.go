package kura

import (
	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

var (
	_ backend.Initializer = (*Initializer)(nil)
	_ backend.Backend     = (*Backend)(nil)
	_ backend.Transaction = (*Transaction)(nil)
	_ backend.Bucket      = (*Bucket)(nil)
	_ backend.Cursor      = (*kdb.Cursor)(nil)
	_ backend.Cursor      = (*kdb.BucketCursor)(nil)
	_ backend.Cursor      = emptyCursor{}
)
