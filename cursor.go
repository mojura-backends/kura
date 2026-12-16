package kura

import (
	"bytes"

	kdb "github.com/mojura/kura"
)

// entryCursor wraps kura.Cursor and latches any storage error into the
// parent Transaction when iteration stops.
type entryCursor struct {
	c      *kdb.Cursor
	parent *Transaction
}

// First moves the cursor to the first entry.
func (e entryCursor) First() (key, value []byte) {
	key, value = e.c.First()
	if key == nil {
		e.parent.recordErr(e.c.Err())
	}

	return key, value
}

// Seek moves the cursor to the first entry >= seekTo.
func (e entryCursor) Seek(seekTo []byte) (key, value []byte) {
	key, value = e.c.Seek(seekTo)
	if key == nil {
		e.parent.recordErr(e.c.Err())
	}

	return key, value
}

// Next moves the cursor to the next entry.
func (e entryCursor) Next() (key, value []byte) {
	key, value = e.c.Next()
	if key == nil {
		e.parent.recordErr(e.c.Err())
	}

	return key, value
}

// Prev moves the cursor to the previous entry.
func (e entryCursor) Prev() (key, value []byte) {
	key, value = e.c.Prev()
	if key == nil {
		e.parent.recordErr(e.c.Err())
	}

	return key, value
}

// Last moves the cursor to the last entry.
func (e entryCursor) Last() (key, value []byte) {
	key, value = e.c.Last()
	if key == nil {
		e.parent.recordErr(e.c.Err())
	}

	return key, value
}

// bucketCursor wraps kura.BucketCursor, clones returned child bucket names so
// callers holding a key across subsequent cursor movements do not observe
// in-place buffer reuse (matching BoltDB cursor slice semantics), and latches
// any storage error into the parent Transaction.
type bucketCursor struct {
	c      *kdb.BucketCursor
	parent *Transaction
}

// First moves the cursor to the first child bucket name.
func (b bucketCursor) First() (key, value []byte) {
	key, value = b.c.First()
	if key == nil {
		b.parent.recordErr(b.c.Err())
	}

	return bytes.Clone(key), value
}

// Seek moves the cursor to the first child bucket name >= seekTo.
func (b bucketCursor) Seek(seekTo []byte) (key, value []byte) {
	key, value = b.c.Seek(seekTo)
	if key == nil {
		b.parent.recordErr(b.c.Err())
	}

	return bytes.Clone(key), value
}

// Next moves the cursor to the next child bucket name.
func (b bucketCursor) Next() (key, value []byte) {
	key, value = b.c.Next()
	if key == nil {
		b.parent.recordErr(b.c.Err())
	}

	return bytes.Clone(key), value
}

// Prev moves the cursor to the previous child bucket name.
func (b bucketCursor) Prev() (key, value []byte) {
	key, value = b.c.Prev()
	if key == nil {
		b.parent.recordErr(b.c.Err())
	}

	return bytes.Clone(key), value
}

// Last moves the cursor to the last child bucket name.
func (b bucketCursor) Last() (key, value []byte) {
	key, value = b.c.Last()
	if key == nil {
		b.parent.recordErr(b.c.Err())
	}

	return bytes.Clone(key), value
}

type emptyCursor struct{}

// First returns (nil, nil) for an empty cursor.
func (emptyCursor) First() (key, value []byte) {
	return nil, nil
}

// Seek returns (nil, nil) for an empty cursor.
func (emptyCursor) Seek([]byte) (key, value []byte) {
	return nil, nil
}

// Next returns (nil, nil) for an empty cursor.
func (emptyCursor) Next() (key, value []byte) {
	return nil, nil
}

// Prev returns (nil, nil) for an empty cursor.
func (emptyCursor) Prev() (key, value []byte) {
	return nil, nil
}

// Last returns (nil, nil) for an empty cursor.
func (emptyCursor) Last() (key, value []byte) {
	return nil, nil
}
