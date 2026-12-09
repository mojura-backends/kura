# Kura &emsp; [![GoDoc][GoDoc Badge]][GoDoc URL] [![Coverage][Coverage Badge]][Coverage URL] [![CI][CI Badge]][CI URL]

[GoDoc Badge]: https://pkg.go.dev/badge/github.com/mojura-backends/kura
[GoDoc URL]: https://pkg.go.dev/github.com/mojura-backends/kura
[Coverage Badge]: https://codecov.io/gh/mojura-backends/kura/branch/main/graph/badge.svg
[Coverage URL]: https://codecov.io/gh/mojura-backends/kura
[CI Badge]: https://github.com/mojura-backends/kura/actions/workflows/ci.yml/badge.svg
[CI URL]: https://github.com/mojura-backends/kura/actions/workflows/ci.yml

`github.com/mojura-backends/kura` is a [`github.com/mojura/backend`](https://github.com/mojura/backend) implementation for [Mojura](https://github.com/mojura/mojura) backed by [Kura](https://github.com/mojura/kura), an embedded, crash-safe key-value store written in pure Go.

## Installation

```sh
go get github.com/mojura-backends/kura
```

Requires Go `1.27.3` or later (see [`go.mod`](go.mod)).

## Usage

### Default Options

Use `kura.New()` to create a `backend.Initializer` with Kura's default options, then call `New(dir)` to open or create a Kura store directory:

```go
package main

import (
	"fmt"
	"log"

	"github.com/mojura/backend"
	"github.com/mojura-backends/kura"
)

func main() {
	init := kura.New()

	be, err := init.New("./data")
	if err != nil {
		log.Fatal(err)
	}
	defer be.Close()

	err = be.Transaction(func(tx backend.Transaction) error {
		bkt, err := tx.GetOrCreateBucket([]byte("entries"))
		if err != nil {
			return err
		}

		return bkt.Put([]byte("hello"), []byte("world"))
	})
	if err != nil {
		log.Fatal(err)
	}

	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		fmt.Printf("value = %s\n", bkt.Get([]byte("hello")))
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

### Custom Kura Options

Use `kura.NewWithOpts(opts)` to configure [`kura.Options`](https://pkg.go.dev/github.com/mojura/kura#Options) (such as `VerifyValueChecksum` or `SyncMode`). Because both this wrapper and the underlying store share the `kura` package name, alias `github.com/mojura/kura` when importing both:

```go
import (
	kura "github.com/mojura-backends/kura"
	kdb "github.com/mojura/kura"
)

init := kura.NewWithOpts(kdb.Options{
	VerifyValueChecksum: true,
	SyncMode:            kdb.SyncFull,
})
```

## Behavior & API Notes

This package implements the interfaces defined in [`github.com/mojura/backend`](https://pkg.go.dev/github.com/mojura/backend):

- **Initializer (`New`, `NewWithOpts`, `Initializer.New`)**: Opens or creates a [Kura](https://github.com/mojura/kura) store directory at `dir` via `kura.NewStoreWithOptions`.
- **Backend (`Backend`)**:
  - `Transaction` runs a read-write transaction (`Store.Update`), committing when the callback returns `nil` and rolling back on error.
  - `ReadTransaction` runs a read-only snapshot transaction (`Store.View`).
  - `Close` closes the underlying Kura store.
- **Transactions (`Transaction`)**:
  - `GetBucket`, `GetOrCreateBucket`, and `DeleteBucket` operate on top-level buckets.
  - `GetOrCreateBucket` returns `kura.ErrTxNotWritable` when called inside a read-only transaction.
- **Buckets (`Bucket`)**:
  - Supports key-value operations (`Get`, `Put`, `Delete`, `ForEach`) and nested child buckets (`GetBucket`, `GetOrCreateBucket`, `DeleteBucket`).
  - `Get` returns `nil` if the key does not exist or cannot be read.
  - `DeleteBucket` removes all entries and nested child buckets under the target bucket.
  - `ForEach` iterates over direct key-value entries in ascending key order, stopping early if the callback returns an error.
  - `Cursor` returns a bidirectional `backend.Cursor`:
    - When child buckets exist, it iterates over child bucket names sorted lexicographically (`bytes.Compare`), returning `(name, nil)` for each step.
    - Otherwise, it scans the bucket's direct key-value entries using Kura's cursor (or returns an empty cursor if scanning fails, such as on a closed transaction).

## Development

Run the test suite with the race detector:

```sh
go test -count=1 -race ./...
```

Check formatting and static analysis:

```sh
gofmt -l .
go vet ./...
```

## License

Licensed under the [MIT License](LICENSE).
