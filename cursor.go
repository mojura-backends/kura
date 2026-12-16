package kura

import (
	"bytes"

	kdb "github.com/mojura/kura"
)

// bucketCursor wraps kura.BucketCursor and clones returned child bucket names
// so callers holding a key across subsequent cursor movements do not observe
// in-place buffer reuse (matching BoltDB cursor slice semantics).
type bucketCursor struct {
	c *kdb.BucketCursor
}

// First moves the cursor to the first child bucket name.
func (b bucketCursor) First() (key, value []byte) {
	key, value = b.c.First()
	return bytes.Clone(key), value
}

// Seek moves the cursor to the first child bucket name >= seekTo.
func (b bucketCursor) Seek(seekTo []byte) (key, value []byte) {
	key, value = b.c.Seek(seekTo)
	return bytes.Clone(key), value
}

// Next moves the cursor to the next child bucket name.
func (b bucketCursor) Next() (key, value []byte) {
	key, value = b.c.Next()
	return bytes.Clone(key), value
}

// Prev moves the cursor to the previous child bucket name.
func (b bucketCursor) Prev() (key, value []byte) {
	key, value = b.c.Prev()
	return bytes.Clone(key), value
}

// Last moves the cursor to the last child bucket name.
func (b bucketCursor) Last() (key, value []byte) {
	key, value = b.c.Last()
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
