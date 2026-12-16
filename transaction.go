package kura

import (
	"errors"

	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// Transaction wraps a kura.Tx to implement backend.Transaction.
type Transaction struct {
	tx  *kdb.Tx
	err error
}

func (t *Transaction) recordErr(err error) {
	if t == nil || err == nil || errors.Is(err, kdb.ErrNotFound) || t.err != nil {
		return
	}

	t.err = err
}

func (t *Transaction) latchedErr() (err error) {
	if t == nil {
		return nil
	}

	return t.err
}

// GetBucket returns the top-level bucket for key.
func (t *Transaction) GetBucket(key []byte) (bkt backend.Bucket) {
	return &Bucket{
		tx:     t.tx,
		b:      t.tx.Bucket(string(key)),
		parent: t,
	}
}

// GetOrCreateBucket returns the top-level bucket for key.
func (t *Transaction) GetOrCreateBucket(key []byte) (bkt backend.Bucket, err error) {
	if err = t.latchedErr(); err != nil {
		return nil, err
	}

	if !t.tx.Writable() {
		return nil, kdb.ErrTxNotWritable
	}

	return &Bucket{
		tx:     t.tx,
		b:      t.tx.Bucket(string(key)),
		parent: t,
	}, nil
}

// DeleteBucket removes all entries and child buckets under key.
func (t *Transaction) DeleteBucket(key []byte) (err error) {
	if err = t.latchedErr(); err != nil {
		return err
	}

	return t.tx.DeleteBucket(string(key))
}
