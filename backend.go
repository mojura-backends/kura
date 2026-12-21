package kura

import (
	"io"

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

// BulkReplace replaces the entire store contents using Kura's external-sorted
// bottom-up B+tree bulk loader. Only bucket creation and Put are supported
// inside fn; read/delete/cursor operations fail with ErrBulkWriteOnly.
func (b *Backend) BulkReplace(fn func(backend.Transaction) error) (err error) {
	return b.BulkReplaceWithOptions(kdb.BulkOptions{}, fn)
}

// BulkReplaceWithOptions replaces the entire store contents using Kura's
// external-sorted bottom-up B+tree bulk loader with the provided options. Only
// bucket creation and Put are supported inside fn; read/delete/cursor
// operations fail with ErrBulkWriteOnly.
func (b *Backend) BulkReplaceWithOptions(opts kdb.BulkOptions, fn func(backend.Transaction) error) (err error) {
	return b.store.BulkReplaceWithOptions(opts, func(loader *kdb.BulkLoader) (err error) {
		t := bulkTransaction{loader: loader}
		err = fn(&t)
		if t.err != nil {
			return t.err
		}

		return err
	})
}

// Read invokes fn with a scoped io.ReadSeeker over the value for key in the
// root keyspace.
func (b *Backend) Read(key []byte, fn func(io.ReadSeeker) error) (err error) {
	return b.store.Read(key, fn)
}

// Write streams a value directly into the root keyspace under key.
func (b *Backend) Write(key []byte, fn func(io.Writer) error) (err error) {
	return b.store.Write(key, fn)
}

// Close closes the underlying kura store.
func (b *Backend) Close() (err error) {
	return b.store.Close()
}
