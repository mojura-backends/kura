package kura

import (
	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// Transaction wraps a kura.Tx to implement backend.Transaction.
type Transaction struct {
	tx *kdb.Tx
}

// GetBucket returns the top-level bucket for key, or nil if it does not exist.
func (t *Transaction) GetBucket(key []byte) (bkt backend.Bucket) {
	return getBucket(t.tx, t.tx.Bucket(dataNamespace), t.tx.Bucket(metaNamespace), key)
}

// GetOrCreateBucket returns the top-level bucket for key, creating it if absent.
func (t *Transaction) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	return getOrCreateBucket(t.tx, t.tx.Bucket(dataNamespace), t.tx.Bucket(metaNamespace), key)
}

// DeleteBucket removes the top-level bucket for key and all of its entries and child buckets.
func (t *Transaction) DeleteBucket(key []byte) (err error) {
	return deleteBucket(t.tx, t.tx.Bucket(dataNamespace), t.tx.Bucket(metaNamespace), key)
}
