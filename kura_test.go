package kura

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mojura/backend"
	kdb "github.com/mojura/kura"
)

func openTestBackend(t *testing.T, opts ...kdb.Options) (be backend.Backend, dir string) {
	t.Helper()

	dir = filepath.Join(t.TempDir(), "store")

	var (
		init backend.Initializer
		err  error
	)

	switch len(opts) {
	case 0:
		init = New()
	default:
		init = NewWithOpts(opts[0])
	}

	if be, err = init.New(dir); err != nil {
		t.Fatalf("init.New(%q) error = %v", dir, err)
	}

	t.Cleanup(func() {
		_ = be.Close()
	})

	return be, dir
}

func Test_Initializer_New_Persistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "persist")
	init := NewWithOpts(kdb.Options{VerifyValueChecksum: true})

	var (
		be  backend.Backend
		err error
	)

	if be, err = init.New(dir); err != nil {
		t.Fatalf("init.New(%q) error = %v", dir, err)
	}

	err = be.Transaction(func(tx backend.Transaction) error {
		bkt, createErr := tx.GetOrCreateBucket([]byte("entries"))
		if createErr != nil {
			return createErr
		}

		return bkt.Put([]byte("k1"), []byte("v1"))
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}

	if err = be.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if be, err = init.New(dir); err != nil {
		t.Fatalf("reopen init.New(%q) error = %v", dir, err)
	}

	defer func() {
		_ = be.Close()
	}()

	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if bkt == nil {
			t.Fatal("GetBucket(entries) = nil, want non-nil")
		}

		if got := bkt.Get([]byte("k1")); !bytes.Equal(got, []byte("v1")) {
			t.Fatalf("Get(k1) = %q, want %q", got, "v1")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Initializer_New_Error(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := New().New(filePath); err == nil {
		t.Fatal("New() on regular file path succeeded, want error")
	}
}

func Test_Backend_Transaction_RollbackAndReadOnly(t *testing.T) {
	be, _ := openTestBackend(t)
	sentinel := errors.New("abort")

	err := be.Transaction(func(tx backend.Transaction) error {
		bkt, createErr := tx.GetOrCreateBucket([]byte("entries"))
		if createErr != nil {
			return createErr
		}

		if putErr := bkt.Put([]byte("k1"), []byte("v1")); putErr != nil {
			return putErr
		}

		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Transaction() error = %v, want %v", err, sentinel)
	}

	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if got := bkt.Get([]byte("k1")); got != nil {
			t.Fatalf("Get(k1) after rollback = %q, want nil", got)
		}

		if _, createErr := tx.GetOrCreateBucket([]byte("entries")); !errors.Is(createErr, kdb.ErrTxNotWritable) {
			t.Fatalf("ReadTransaction GetOrCreateBucket() error = %v, want ErrTxNotWritable", createErr)
		}

		if delErr := tx.DeleteBucket([]byte("entries")); !errors.Is(delErr, kdb.ErrTxNotWritable) {
			t.Fatalf("ReadTransaction DeleteBucket() error = %v, want ErrTxNotWritable", delErr)
		}

		bkt = tx.GetBucket([]byte("entries"))
		if _, createErr := bkt.GetOrCreateBucket([]byte("sub")); !errors.Is(createErr, kdb.ErrTxNotWritable) {
			t.Fatalf("Bucket GetOrCreateBucket() error = %v, want ErrTxNotWritable", createErr)
		}

		if delErr := bkt.DeleteBucket([]byte("sub")); !errors.Is(delErr, kdb.ErrTxNotWritable) {
			t.Fatalf("Bucket DeleteBucket() error = %v, want ErrTxNotWritable", delErr)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Bucket_CRUD(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		bkt, createErr := tx.GetOrCreateBucket([]byte("entries"))
		if createErr != nil {
			return createErr
		}

		if bkt == nil {
			t.Fatal("GetOrCreateBucket(entries) = nil")
		}

		if putErr := bkt.Put([]byte("empty-val"), []byte{}); putErr != nil {
			return putErr
		}

		if got := bkt.Get([]byte("empty-val")); got == nil || len(got) != 0 {
			t.Fatalf("Get(empty-val) = %#v, want non-nil empty slice", got)
		}

		if got := bkt.Get([]byte("absent")); got != nil {
			t.Fatalf("Get(absent) = %#v, want nil", got)
		}

		if delErr := bkt.Delete([]byte("empty-val")); delErr != nil {
			return delErr
		}

		if got := bkt.Get([]byte("empty-val")); got != nil {
			t.Fatalf("Get(empty-val) after Delete = %#v, want nil", got)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}
}

func Test_Bucket_DeleteBucket_Recursive(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		root, createErr := tx.GetOrCreateBucket([]byte("rel"))
		if createErr != nil {
			return createErr
		}

		if putErr := root.Put([]byte("rootKey"), []byte("rootVal")); putErr != nil {
			return putErr
		}

		child, childErr := root.GetOrCreateBucket([]byte("author"))
		if childErr != nil {
			return childErr
		}

		if putErr := child.Put([]byte("e1"), []byte("1")); putErr != nil {
			return putErr
		}

		grandchild, gcErr := child.GetOrCreateBucket([]byte("nested"))
		if gcErr != nil {
			return gcErr
		}

		if putErr := grandchild.Put([]byte("e2"), []byte("2")); putErr != nil {
			return putErr
		}

		if delErr := root.DeleteBucket([]byte("author")); delErr != nil {
			return delErr
		}

		if got := root.Get([]byte("rootKey")); !bytes.Equal(got, []byte("rootVal")) {
			t.Fatalf("root.Get(rootKey) = %q, want %q", got, "rootVal")
		}

		if got := root.GetBucket([]byte("author")).Get([]byte("e1")); got != nil {
			t.Fatalf("root.Get(author/e1) after Bucket.DeleteBucket = %q, want nil", got)
		}

		if got := root.GetBucket([]byte("author")).GetBucket([]byte("nested")).Get([]byte("e2")); got != nil {
			t.Fatalf("root.Get(author/nested/e2) after Bucket.DeleteBucket = %q, want nil", got)
		}

		if delErr := tx.DeleteBucket([]byte("rel")); delErr != nil {
			return delErr
		}

		reopened := tx.GetBucket([]byte("rel"))
		if got := reopened.Get([]byte("rootKey")); got != nil {
			t.Fatalf("reopened.Get(rootKey) = %q, want nil", got)
		}

		if got := reopened.GetBucket([]byte("author")).Get([]byte("e1")); got != nil {
			t.Fatalf("reopened.Get(author/e1) = %q, want nil", got)
		}

		if got := reopened.GetBucket([]byte("author")).GetBucket([]byte("nested")).Get([]byte("e2")); got != nil {
			t.Fatalf("reopened.Get(author/nested/e2) = %q, want nil", got)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}
}

func Test_Bucket_ForEach(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		bkt, createErr := tx.GetOrCreateBucket([]byte("entries"))
		if createErr != nil {
			return createErr
		}

		for _, kv := range []struct{ k, v string }{
			{"b", "vb"},
			{"a", "va"},
			{"d", "vd"},
		} {
			if putErr := bkt.Put([]byte(kv.k), []byte(kv.v)); putErr != nil {
				return putErr
			}
		}

		type item struct {
			key string
			val string
		}

		var got []item
		if feErr := bkt.ForEach(func(k, v []byte) error {
			got = append(got, item{
				key: string(k),
				val: string(v),
			})
			return nil
		}); feErr != nil {
			return feErr
		}

		want := []item{
			{key: "a", val: "va"},
			{key: "b", val: "vb"},
			{key: "d", val: "vd"},
		}

		if len(got) != len(want) {
			t.Fatalf("ForEach len = %d, want %d (%+v)", len(got), len(want), got)
		}

		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("ForEach[%d] = %+v, want %+v", i, got[i], want[i])
			}
		}

		stopErr := errors.New("stop")
		var count int
		feErr := bkt.ForEach(func(k, v []byte) error {
			count++
			return stopErr
		})
		if !errors.Is(feErr, stopErr) || count != 1 {
			t.Fatalf("ForEach early stop = (%v, count=%d), want (%v, count=1)", feErr, count, stopErr)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}
}

func Test_Cursor_Navigation(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		if _, createErr := tx.GetOrCreateBucket([]byte("empty")); createErr != nil {
			return createErr
		}

		flat, flatErr := tx.GetOrCreateBucket([]byte("flat"))
		if flatErr != nil {
			return flatErr
		}

		for _, kv := range []struct{ k, v string }{
			{"b", "2"},
			{"d", "4"},
			{"f", "6"},
		} {
			if putErr := flat.Put([]byte(kv.k), []byte(kv.v)); putErr != nil {
				return putErr
			}
		}

		rel, relErr := tx.GetOrCreateBucket([]byte("rel"))
		if relErr != nil {
			return relErr
		}

		for _, name := range []string{"b", "aa", "cc"} {
			child, cErr := rel.GetOrCreateBucket([]byte(name))
			if cErr != nil {
				return cErr
			}

			if putErr := child.Put([]byte("id1"), []byte("1")); putErr != nil {
				return putErr
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	type step struct {
		op   string
		arg  string
		want string
		nilV bool
	}

	type testcase struct {
		name   string
		bucket string
		steps  []step
	}

	tests := []testcase{
		{
			name:   "empty bucket",
			bucket: "empty",
			steps: []step{
				{op: "First", want: ""},
				{op: "Last", want: ""},
				{op: "Seek", arg: "a", want: ""},
			},
		},
		{
			name:   "flat kura cursor reversals",
			bucket: "flat",
			steps: []step{
				{op: "First", want: "b"},
				{op: "Next", want: "d"},
				{op: "Prev", want: "b"},
				{op: "Next", want: "d"},
				{op: "Next", want: "f"},
				{op: "Prev", want: "d"},
				{op: "Seek", arg: "c", want: "d"},
				{op: "Prev", want: "b"},
				{op: "Prev", want: ""},
				{op: "Last", want: "f"},
				{op: "Prev", want: "d"},
				{op: "Next", want: "f"},
				{op: "Next", want: ""},
				{op: "Seek", arg: "z", want: ""},
				{op: "Prev", want: ""},
				{op: "Last", want: "f"},
			},
		},
		{
			name:   "child buckets sorted lexicographically",
			bucket: "rel",
			steps: []step{
				{op: "First", want: "aa", nilV: true},
				{op: "Next", want: "b", nilV: true},
				{op: "Next", want: "cc", nilV: true},
				{op: "Next", want: ""},
				{op: "Last", want: "cc", nilV: true},
				{op: "Prev", want: "b", nilV: true},
				{op: "Prev", want: "aa", nilV: true},
				{op: "Prev", want: ""},
				{op: "Seek", arg: "ab", want: "b", nilV: true},
				{op: "Prev", want: "aa", nilV: true},
				{op: "Seek", arg: "z", want: ""},
				{op: "Prev", want: ""},
				{op: "Last", want: "cc", nilV: true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			readErr := be.ReadTransaction(func(tx backend.Transaction) error {
				cur := tx.GetBucket([]byte(tt.bucket)).Cursor()
				for i, s := range tt.steps {
					var k, v []byte
					switch s.op {
					case "First":
						k, v = cur.First()
					case "Last":
						k, v = cur.Last()
					case "Next":
						k, v = cur.Next()
					case "Prev":
						k, v = cur.Prev()
					case "Seek":
						k, v = cur.Seek([]byte(s.arg))
					}

					if string(k) != s.want {
						t.Fatalf("step %d (%s %q) key = %q, want %q", i, s.op, s.arg, k, s.want)
					}

					if s.want != "" && s.nilV != (v == nil) {
						t.Fatalf("step %d (%s %q) value nil = %v, want %v", i, s.op, s.arg, v == nil, s.nilV)
					}
				}

				return nil
			})
			if readErr != nil {
				t.Fatalf("ReadTransaction() error = %v", readErr)
			}
		})
	}
}

func Test_Bucket_Cursor_ClosedTx(t *testing.T) {
	be, _ := openTestBackend(t)

	var bkt backend.Bucket
	err := be.ReadTransaction(func(tx backend.Transaction) error {
		bkt = tx.GetBucket([]byte("entries"))
		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}

	cur := bkt.Cursor()
	if k, v := cur.First(); k != nil || v != nil {
		t.Fatalf("closed First() = (%v, %v), want (nil, nil)", k, v)
	}

	if k, v := cur.Last(); k != nil || v != nil {
		t.Fatalf("closed Last() = (%v, %v), want (nil, nil)", k, v)
	}

	if k, v := cur.Seek([]byte("a")); k != nil || v != nil {
		t.Fatalf("closed Seek() = (%v, %v), want (nil, nil)", k, v)
	}

	if k, v := cur.Next(); k != nil || v != nil {
		t.Fatalf("closed Next() = (%v, %v), want (nil, nil)", k, v)
	}

	if k, v := cur.Prev(); k != nil || v != nil {
		t.Fatalf("closed Prev() = (%v, %v), want (nil, nil)", k, v)
	}
}
