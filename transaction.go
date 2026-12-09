package kura

import (
	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// Transaction wraps a kura.Tx to implement backend.Transaction.
type Transaction struct {
	tx *kdb.Tx
}

// GetBucket returns the top-level bucket for key.
func (t *Transaction) GetBucket(key []byte) (bkt backend.Bucket) {
	return &Bucket{
		tx: t.tx,
		b:  t.tx.Bucket(string(key)),
	}
}

// GetOrCreateBucket returns the top-level bucket for key.
func (t *Transaction) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if !t.tx.Writable() {
		return nil, kdb.ErrTxNotWritable
	}

	return &Bucket{
		tx: t.tx,
		b:  t.tx.Bucket(string(key)),
	}, nil
}

// DeleteBucket removes all entries and child buckets under key.
func (t *Transaction) DeleteBucket(key []byte) (err error) {
	if !t.tx.Writable() {
		return kdb.ErrTxNotWritable
	}

	return deleteBucket(t.tx.Bucket(string(key)))
}
