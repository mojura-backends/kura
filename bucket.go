package kura

import (
	"bytes"

	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// Bucket wraps a kura.TxBucket to implement backend.Bucket.
type Bucket struct {
	tx *kdb.Tx
	b  *kdb.TxBucket
}

// Get returns the value for key, or nil if the key does not exist.
func (b *Bucket) Get(key []byte) (value []byte) {
	var err error
	if value, err = b.b.Get(key); err != nil {
		return nil
	}

	return value
}

// Put stores value under key in the bucket.
func (b *Bucket) Put(key, value []byte) (err error) {
	return b.b.Put(key, value)
}

// Delete removes key from the bucket.
func (b *Bucket) Delete(key []byte) (err error) {
	return b.b.Delete(key)
}

// Cursor returns a bidirectional cursor over the bucket's entries and child buckets.
func (b *Bucket) Cursor() (cur backend.Cursor) {
	return &Cursor{b: b.b}
}

// GetBucket returns the child bucket for key.
func (b *Bucket) GetBucket(key []byte) (bkt backend.Bucket) {
	return &Bucket{
		tx: b.tx,
		b:  b.b.Bucket(string(key)),
	}
}

// GetOrCreateBucket returns the child bucket for key.
func (b *Bucket) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if !b.tx.Writable() {
		return nil, kdb.ErrTxNotWritable
	}

	return &Bucket{
		tx: b.tx,
		b:  b.b.Bucket(string(key)),
	}, nil
}

// DeleteBucket removes all entries and nested buckets under the child bucket key.
func (b *Bucket) DeleteBucket(key []byte) (err error) {
	if !b.tx.Writable() {
		return kdb.ErrTxNotWritable
	}

	return deleteBucket(b.b.Bucket(string(key)))
}

// ForEach invokes fn for each entry and non-empty child bucket in sorted key order.
// Child buckets are passed with a nil value.
func (b *Bucket) ForEach(fn func(key, value []byte) error) (err error) {
	var (
		cur      *kdb.Cursor
		children [][]byte
	)

	if children, err = collectSortedChildBuckets(b.b); err != nil {
		return err
	}

	if cur, err = b.b.Scan(nil, nil); err != nil {
		return err
	}

	defer func() {
		_ = cur.Close()
	}()

	var childIdx int
	for cur.Next() {
		k, v := cur.Key(), cur.Value()
		for childIdx < len(children) && bytes.Compare(children[childIdx], k) < 0 {
			if err = fn(children[childIdx], nil); err != nil {
				return err
			}

			childIdx++
		}

		if err = fn(k, v); err != nil {
			return err
		}
	}

	if err = cur.Err(); err != nil {
		return err
	}

	for childIdx < len(children) {
		if err = fn(children[childIdx], nil); err != nil {
			return err
		}

		childIdx++
	}

	return nil
}
