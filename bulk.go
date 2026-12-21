package kura

import (
	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// bulkTransaction wraps a kura.BulkLoader to implement backend.Transaction
// during Backend.BulkReplace and Backend.BulkReplaceWithOptions.
type bulkTransaction struct {
	loader *kdb.BulkLoader
	err    error
}

func (t *bulkTransaction) recordErr(err error) {
	if t == nil || err == nil || t.err != nil {
		return
	}

	t.err = err
}

func (t *bulkTransaction) latchedErr() (err error) {
	if t == nil {
		return nil
	}

	return t.err
}

// GetBucket returns the top-level bulk bucket for key.
func (t *bulkTransaction) GetBucket(key []byte) (bkt backend.Bucket) {
	return &bulkBucket{
		b:      t.loader.Bucket(string(key)),
		parent: t,
	}
}

// GetOrCreateBucket returns the top-level bulk bucket for key.
func (t *bulkTransaction) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if err = t.latchedErr(); err != nil {
		return nil, err
	}

	return &bulkBucket{
		b:      t.loader.Bucket(string(key)),
		parent: t,
	}, nil
}

// DeleteBucket is unsupported during bulk replacement and returns ErrBulkWriteOnly.
func (t *bulkTransaction) DeleteBucket([]byte) (err error) {
	return ErrBulkWriteOnly
}

// bulkBucket wraps a kura.BulkBucket to implement backend.Bucket during
// Backend.BulkReplace and Backend.BulkReplaceWithOptions.
type bulkBucket struct {
	b      *kdb.BulkBucket
	parent *bulkTransaction
}

// Get is unsupported during bulk replacement; it latches ErrBulkWriteOnly and returns nil.
func (b *bulkBucket) Get([]byte) (value []byte) {
	b.parent.recordErr(ErrBulkWriteOnly)
	return nil
}

// Put stages value under key in the bucket for bulk replacement.
func (b *bulkBucket) Put(key, value []byte) (err error) {
	if err = b.parent.latchedErr(); err != nil {
		return err
	}

	return b.b.Put(key, value)
}

// Delete is unsupported during bulk replacement and returns ErrBulkWriteOnly.
func (b *bulkBucket) Delete([]byte) (err error) {
	return ErrBulkWriteOnly
}

// Cursor is unsupported during bulk replacement; it latches ErrBulkWriteOnly and returns an empty cursor.
func (b *bulkBucket) Cursor() (cur backend.Cursor) {
	b.parent.recordErr(ErrBulkWriteOnly)
	return emptyCursor{}
}

// GetBucket returns the nested bulk bucket for key.
func (b *bulkBucket) GetBucket(key []byte) (bkt backend.Bucket) {
	return &bulkBucket{
		b:      b.b.Bucket(string(key)),
		parent: b.parent,
	}
}

// GetOrCreateBucket returns the nested bulk bucket for key.
func (b *bulkBucket) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if err = b.parent.latchedErr(); err != nil {
		return nil, err
	}

	return &bulkBucket{
		b:      b.b.Bucket(string(key)),
		parent: b.parent,
	}, nil
}

// DeleteBucket is unsupported during bulk replacement and returns ErrBulkWriteOnly.
func (b *bulkBucket) DeleteBucket([]byte) (err error) {
	return ErrBulkWriteOnly
}

// ForEach is unsupported during bulk replacement and returns ErrBulkWriteOnly.
func (b *bulkBucket) ForEach(func(key, value []byte) error) (err error) {
	return ErrBulkWriteOnly
}
