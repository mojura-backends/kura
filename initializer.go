package kura

import (
	"fmt"

	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

// New returns a new Initializer with default kura options.
func New() (out backend.Initializer) {
	return NewWithOpts(kdb.Options{})
}

// NewWithOpts returns a new Initializer with the provided kura options.
func NewWithOpts(opts kdb.Options) (out backend.Initializer) {
	var i Initializer
	i.opts = opts
	return &i
}

// Initializer initializes a kura backend.
type Initializer struct {
	opts kdb.Options
}

// New opens or creates a kura store at dir and returns it as a backend.Backend.
func (i *Initializer) New(dir string) (b backend.Backend, err error) {
	var be Backend
	if be.store, err = kdb.NewStoreWithOptions(dir, i.opts); err != nil {
		return nil, fmt.Errorf("open kura store %q: %w", dir, err)
	}

	return &be, nil
}
