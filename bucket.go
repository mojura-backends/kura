package kura

import (
	"errors"
	"io"
	"os"

	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

var errNotFound = errors.Join(kdb.ErrNotFound, os.ErrNotExist)

// Bucket wraps a kura.TxBucket to implement backend.Bucket.
type Bucket struct {
	tx     *kdb.Tx
	b      *kdb.TxBucket
	parent *Transaction
}

// Get returns the value for key, or nil if the key does not exist.
func (b *Bucket) Get(key []byte) (value []byte) {
	var err error
	if value, err = b.b.Get(key); err != nil {
		b.parent.recordErr(err)
		return nil
	}

	return value
}

// Put stores value under key in the bucket.
func (b *Bucket) Put(key, value []byte) (err error) {
	if err = b.parent.latchedErr(); err != nil {
		return err
	}

	return b.b.Put(key, value)
}

// Delete removes key from the bucket.
func (b *Bucket) Delete(key []byte) (err error) {
	if err = b.parent.latchedErr(); err != nil {
		return err
	}

	return b.b.Delete(key)
}

// Cursor returns a bidirectional cursor over the bucket's entries or child buckets.
func (b *Bucket) Cursor() (cur backend.Cursor) {
	var (
		has bool
		err error
	)

	if has, err = b.b.HasBuckets(); err != nil {
		b.parent.recordErr(err)
		return emptyCursor{}
	}

	if has {
		var bc *kdb.BucketCursor
		if bc, err = b.b.BucketCursor(); err != nil {
			b.parent.recordErr(err)
			return emptyCursor{}
		}

		return bucketCursor{c: bc, parent: b.parent}
	}

	var c *kdb.Cursor
	if c, err = b.b.Scan(nil, nil); err != nil {
		b.parent.recordErr(err)
		return emptyCursor{}
	}

	return entryCursor{c: c, parent: b.parent}
}

// GetBucket returns the child bucket for key.
func (b *Bucket) GetBucket(key []byte) (bkt backend.Bucket) {
	return &Bucket{
		tx:     b.tx,
		b:      b.b.Bucket(string(key)),
		parent: b.parent,
	}
}

// GetOrCreateBucket returns the child bucket for key.
func (b *Bucket) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if err = b.parent.latchedErr(); err != nil {
		return nil, err
	}

	if !b.tx.Writable() {
		return nil, kdb.ErrTxNotWritable
	}

	return &Bucket{
		tx:     b.tx,
		b:      b.b.Bucket(string(key)),
		parent: b.parent,
	}, nil
}

// DeleteBucket removes all entries and nested buckets under the child bucket key.
func (b *Bucket) DeleteBucket(key []byte) (err error) {
	if err = b.parent.latchedErr(); err != nil {
		return err
	}

	return b.b.DeleteBucket(string(key))
}

// ForEach invokes fn for each direct entry in the bucket in ascending key order.
func (b *Bucket) ForEach(fn func(key, value []byte) error) (err error) {
	return b.b.ForEach(fn)
}

// Read invokes fn with a scoped io.ReadSeeker over the value for key in the
// bucket.
func (b *Bucket) Read(key []byte, fn func(io.ReadSeeker) error) (err error) {
	if fn == nil {
		if err = b.b.Read(key, nil); errors.Is(err, kdb.ErrNotFound) {
			return errNotFound
		}

		return err
	}

	var (
		fnErr  error
		called bool
	)

	err = b.b.Read(key, func(r io.ReadSeeker) error {
		called = true
		fnErr = fn(r)
		return fnErr
	})
	if err != nil {
		if errors.Is(err, kdb.ErrNotFound) {
			return errNotFound
		}

		if !called || fnErr == nil {
			// Storage/backend error (e.g. value-log corruption, closed tx), not caller's fn error.
			b.parent.recordErr(err)
		}

		return err
	}

	return nil
}

// Write streams a value directly into the bucket under key.
func (b *Bucket) Write(key []byte, fn func(io.Writer) error) (err error) {
	if err = b.parent.latchedErr(); err != nil {
		return err
	}

	return b.b.Write(key, fn)
}
