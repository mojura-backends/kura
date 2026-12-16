package kura

import (
	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// Backend wraps a kura.Store to implement backend.Backend.
type Backend struct {
	store *kdb.Store
}

// Transaction executes fn within a read-write transaction.
func (b *Backend) Transaction(fn func(backend.Transaction) error) (err error) {
	return b.store.Update(func(tx *kdb.Tx) (err error) {
		t := Transaction{tx: tx}
		err = fn(&t)
		if t.err != nil {
			return t.err
		}

		return err
	})
}

// ReadTransaction executes fn within a read-only transaction.
func (b *Backend) ReadTransaction(fn func(backend.Transaction) error) (err error) {
	return b.store.View(func(tx *kdb.Tx) (err error) {
		t := Transaction{tx: tx}
		err = fn(&t)
		if t.err != nil {
			return t.err
		}

		return err
	})
}

// Compact compacts the underlying kura store.
func (b *Backend) Compact() (err error) {
	return b.store.Compact()
}

// Close closes the underlying kura store.
func (b *Backend) Close() (err error) {
	return b.store.Close()
}
