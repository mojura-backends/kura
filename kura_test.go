package kura

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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

func Test_Bucket_Cursor_ChildBuckets(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		rel, createErr := tx.GetOrCreateBucket([]byte("rel"))
		if createErr != nil {
			return createErr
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

		// Create a child bucket that only contains a grandchild bucket (no direct keys).
		nested, nestedErr := rel.GetOrCreateBucket([]byte("nested"))
		if nestedErr != nil {
			return nestedErr
		}

		grandchild, gcErr := nested.GetOrCreateBucket([]byte("leaf"))
		if gcErr != nil {
			return gcErr
		}

		return grandchild.Put([]byte("k"), []byte("v"))
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	collectAll := func(cur backend.Cursor) (keys []string) {
		for k, v := cur.First(); k != nil; k, v = cur.Next() {
			if v != nil {
				t.Fatalf("child bucket cursor value for %q = %q, want nil", k, v)
			}

			keys = append(keys, string(k))
		}

		return keys
	}

	assertKeys := func(label string, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", label, got, want)
		}

		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s[%d] = %q, want %q (full: %v)", label, i, got[i], want[i], got)
			}
		}
	}

	// Verify committed state including nested-only child bucket.
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		cur := tx.GetBucket([]byte("rel")).Cursor()
		assertKeys("committed forward", collectAll(cur), []string{"aa", "b", "cc", "nested"})

		var rev []string
		for k, v := cur.Last(); k != nil; k, v = cur.Prev() {
			if v != nil {
				t.Fatalf("reverse value for %q = %q, want nil", k, v)
			}

			rev = append(rev, string(k))
		}

		assertKeys("committed reverse", rev, []string{"nested", "cc", "b", "aa"})

		if k, v := cur.Seek([]byte("c")); string(k) != "cc" || v != nil {
			t.Fatalf("Seek(c) = (%q, %v), want (\"cc\", nil)", k, v)
		}

		if k, v := cur.Next(); string(k) != "nested" || v != nil {
			t.Fatalf("Next() after Seek(c) = (%q, %v), want (\"nested\", nil)", k, v)
		}

		if k, v := cur.Prev(); string(k) != "cc" || v != nil {
			t.Fatalf("Prev() = (%q, %v), want (\"cc\", nil)", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}

	// Verify pending writes and deletes inside a writable transaction.
	err = be.Transaction(func(tx backend.Transaction) error {
		rel := tx.GetBucket([]byte("rel"))

		added, addErr := rel.GetOrCreateBucket([]byte("a"))
		if addErr != nil {
			return addErr
		}

		if putErr := added.Put([]byte("k"), []byte("v")); putErr != nil {
			return putErr
		}

		if delErr := rel.DeleteBucket([]byte("b")); delErr != nil {
			return delErr
		}

		// Removing the only key in "cc" makes it empty and removes it from child bucket cursor.
		if delErr := rel.GetBucket([]byte("cc")).Delete([]byte("id1")); delErr != nil {
			return delErr
		}

		cur := rel.Cursor()
		assertKeys("pending tx", collectAll(cur), []string{"a", "aa", "nested"})

		if k, v := cur.Seek([]byte("aa")); string(k) != "aa" || v != nil {
			t.Fatalf("pending Seek(aa) = (%q, %v), want (\"aa\", nil)", k, v)
		}

		if k, v := cur.Next(); string(k) != "nested" || v != nil {
			t.Fatalf("pending Next() = (%q, %v), want (\"nested\", nil)", k, v)
		}

		if k, v := cur.Prev(); string(k) != "aa" || v != nil {
			t.Fatalf("pending Prev() = (%q, %v), want (\"aa\", nil)", k, v)
		}

		// Delete all remaining child buckets and add a direct entry to confirm fallback to key cursor.
		for _, name := range []string{"a", "aa", "nested"} {
			if delErr := rel.DeleteBucket([]byte(name)); delErr != nil {
				return delErr
			}
		}

		if putErr := rel.Put([]byte("direct"), []byte("val")); putErr != nil {
			return putErr
		}

		k, v := rel.Cursor().First()
		if string(k) != "direct" || string(v) != "val" {
			t.Fatalf("fallback First() = (%q, %q), want (\"direct\", \"val\")", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}
}

func Test_Backend_Compact(t *testing.T) {
	be, _ := openTestBackend(t)

	kbe, ok := be.(*Backend)
	if !ok {
		t.Fatalf("backend type = %T, want *Backend", be)
	}

	for round := range 3 {
		err := be.Transaction(func(tx backend.Transaction) error {
			entries, createErr := tx.GetOrCreateBucket([]byte("entries"))
			if createErr != nil {
				return createErr
			}

			for i := range 20 {
				key := fmt.Sprintf("k%02d", i)
				val := fmt.Sprintf("r%d-v%02d", round, i)
				if putErr := entries.Put([]byte(key), []byte(val)); putErr != nil {
					return putErr
				}
			}

			if round == 2 {
				if delErr := entries.Delete([]byte("k05")); delErr != nil {
					return delErr
				}
			}

			rel, relErr := tx.GetOrCreateBucket([]byte("rel"))
			if relErr != nil {
				return relErr
			}

			child, childErr := rel.GetOrCreateBucket([]byte("child"))
			if childErr != nil {
				return childErr
			}

			return child.Put([]byte("id1"), []byte("1"))
		})
		if err != nil {
			t.Fatalf("Transaction(round=%d) error = %v", round, err)
		}
	}

	if err := kbe.Compact(); err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	err := be.ReadTransaction(func(tx backend.Transaction) error {
		entries := tx.GetBucket([]byte("entries"))
		if got := entries.Get([]byte("k05")); got != nil {
			t.Fatalf("Get(k05) after Compact = %q, want nil", got)
		}

		if got := entries.Get([]byte("k00")); string(got) != "r2-v00" {
			t.Fatalf("Get(k00) after Compact = %q, want %q", got, "r2-v00")
		}

		if got := entries.Get([]byte("k19")); string(got) != "r2-v19" {
			t.Fatalf("Get(k19) after Compact = %q, want %q", got, "r2-v19")
		}

		relCur := tx.GetBucket([]byte("rel")).Cursor()
		if k, v := relCur.First(); string(k) != "child" || v != nil {
			t.Fatalf("rel.Cursor().First() after Compact = (%q, %v), want (\"child\", nil)", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}

	if err = kbe.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if err = kbe.Compact(); !errors.Is(err, kdb.ErrClosed) {
		t.Fatalf("Compact() after Close() error = %v, want ErrClosed", err)
	}
}

func Test_Bucket_Cursor_NonAliasingKeys(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		rel, createErr := tx.GetOrCreateBucket([]byte("rel"))
		if createErr != nil {
			return createErr
		}

		for _, name := range []string{"user_1", "user_2", "user_3", "user_4"} {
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

	err = be.ReadTransaction(func(tx backend.Transaction) error {
		cur := tx.GetBucket([]byte("rel")).Cursor()

		firstKey, _ := cur.First()
		nextKey, _ := cur.Next()
		seekKey, _ := cur.Seek([]byte("user_3"))
		lastKey, _ := cur.Last()
		prevKey, _ := cur.Prev()

		if string(firstKey) != "user_1" {
			t.Fatalf("firstKey mutated to %q, want %q", firstKey, "user_1")
		}

		if string(nextKey) != "user_2" {
			t.Fatalf("nextKey mutated to %q, want %q", nextKey, "user_2")
		}

		if string(seekKey) != "user_3" {
			t.Fatalf("seekKey mutated to %q, want %q", seekKey, "user_3")
		}

		if string(lastKey) != "user_4" {
			t.Fatalf("lastKey mutated to %q, want %q", lastKey, "user_4")
		}

		if string(prevKey) != "user_3" {
			t.Fatalf("prevKey mutated to %q, want %q", prevKey, "user_3")
		}

		// Mutating a returned key must not affect subsequent cursor operations.
		firstKey[0] = 'X'
		if k, _ := cur.First(); string(k) != "user_1" {
			t.Fatalf("First() after caller mutation = %q, want %q", k, "user_1")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Bucket_Cursor_MixedEntriesAndChildBuckets(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		mixed, createErr := tx.GetOrCreateBucket([]byte("mixed"))
		if createErr != nil {
			return createErr
		}

		if putErr := mixed.Put([]byte("direct_a"), []byte("va")); putErr != nil {
			return putErr
		}

		child, cErr := mixed.GetOrCreateBucket([]byte("child_1"))
		if cErr != nil {
			return cErr
		}

		return child.Put([]byte("k"), []byte("v"))
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	// When both direct entries and child buckets exist, Cursor() iterates child buckets.
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		cur := tx.GetBucket([]byte("mixed")).Cursor()
		if k, v := cur.First(); string(k) != "child_1" || v != nil {
			t.Fatalf("mixed Cursor().First() = (%q, %v), want (\"child_1\", nil)", k, v)
		}

		if k, v := cur.Next(); k != nil || v != nil {
			t.Fatalf("mixed Cursor().Next() = (%q, %v), want (nil, nil)", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}

	// After deleting the child bucket, Cursor() falls back to direct entries.
	err = be.Transaction(func(tx backend.Transaction) error {
		mixed := tx.GetBucket([]byte("mixed"))
		if delErr := mixed.DeleteBucket([]byte("child_1")); delErr != nil {
			return delErr
		}

		cur := mixed.Cursor()
		if k, v := cur.First(); string(k) != "direct_a" || string(v) != "va" {
			t.Fatalf("after DeleteBucket Cursor().First() = (%q, %q), want (\"direct_a\", \"va\")", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}
}

func findStoreFile(t *testing.T, dir, name string) (path string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !d.IsDir() && d.Name() == name {
			path = p
		}

		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(%q) error = %v", dir, err)
	}

	if path == "" {
		t.Fatalf("could not find %q under %q", name, dir)
	}

	return path
}

func Test_ErrorLatch_CorruptValueLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "corrupt-vlog")
	init := NewWithOpts(kdb.Options{
		VerifyValueChecksum: true,
		DisableAutoCompact:  true,
	})

	be, err := init.New(dir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Write an external value (> inline threshold) so it is stored in values.log.
	largeVal := bytes.Repeat([]byte("A"), 512)
	err = be.Transaction(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		if putErr := bkt.Put([]byte("good"), []byte("inline")); putErr != nil {
			return putErr
		}

		return bkt.Put([]byte("corrupt"), largeVal)
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	if err = be.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Corrupt values.log header/payload on disk so Kura fails reading "corrupt".
	vlogPath := findStoreFile(t, dir, "values.log")
	data, err := os.ReadFile(vlogPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", vlogPath, err)
	}

	for i := range data {
		data[i] ^= 0xff
	}

	if err = os.WriteFile(vlogPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", vlogPath, err)
	}

	be, err = init.New(dir)
	if err != nil {
		t.Fatalf("reopen New() error = %v", err)
	}

	t.Cleanup(func() {
		_ = be.Close()
	})

	// 1. ReadTransaction: Bucket.Get latches the corruption error and overrides
	//    a caller's "not found" sentinel (and nil).
	sentinelNotFound := errors.New("entry was not found")
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if val := bkt.Get([]byte("corrupt")); val != nil {
			t.Fatalf("Get(corrupt) = %q, want nil", val)
		}

		return sentinelNotFound
	})
	if err == nil {
		t.Fatal("ReadTransaction(Get corrupt) error = nil, want storage error")
	}

	if errors.Is(err, sentinelNotFound) {
		t.Fatalf("ReadTransaction(Get corrupt) error = %v, should not match sentinelNotFound", err)
	}

	// 2. ReadTransaction returning nil still propagates the latched error (e.g. Exists).
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		_ = bkt.Get([]byte("corrupt"))
		return nil
	})
	if err == nil {
		t.Fatal("ReadTransaction(Exists corrupt) error = nil, want storage error")
	}

	// 3. Create-if-absent Transaction must abort and NOT overwrite the corrupted record,
	//    even if the callback ignores Put's error and returns nil.
	err = be.Transaction(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		if bkt.Get([]byte("corrupt")) == nil {
			if putErr := bkt.Put([]byte("corrupt"), []byte("overwritten")); putErr == nil {
				t.Fatal("Put() after latched read error = nil, want latched error")
			}

			if delErr := bkt.Delete([]byte("good")); delErr == nil {
				t.Fatal("Delete() after latched read error = nil, want latched error")
			}

			if _, subErr := bkt.GetOrCreateBucket([]byte("sub")); subErr == nil {
				t.Fatal("bkt.GetOrCreateBucket() after latched read error = nil, want latched error")
			}

			if delBktErr := bkt.DeleteBucket([]byte("sub")); delBktErr == nil {
				t.Fatal("bkt.DeleteBucket() after latched read error = nil, want latched error")
			}

			if _, topErr := tx.GetOrCreateBucket([]byte("other")); topErr == nil {
				t.Fatal("tx.GetOrCreateBucket() after latched read error = nil, want latched error")
			}

			if topDelErr := tx.DeleteBucket([]byte("entries")); topDelErr == nil {
				t.Fatal("tx.DeleteBucket() after latched read error = nil, want latched error")
			}
		}

		// Even returning nil must abort the write transaction.
		return nil
	})
	if err == nil {
		t.Fatal("create-if-absent Transaction() error = nil, want storage error")
	}

	// Confirm "corrupt" was NOT overwritten (reading it still fails, not "overwritten").
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if val := bkt.Get([]byte("corrupt")); val != nil {
			t.Fatalf("corrupt key was overwritten with %q", val)
		}

		return nil
	})
	if err == nil {
		t.Fatal("ReadTransaction after aborted write error = nil, want storage error")
	}

	// 4. Cursor iteration over the corrupted entry latches c.Err() across all ops.
	for _, op := range []string{"First", "Seek", "Next", "Last", "Prev"} {
		t.Run("entryCursor_"+op, func(t *testing.T) {
			curErr := be.ReadTransaction(func(tx backend.Transaction) error {
				cur := tx.GetBucket([]byte("entries")).Cursor()
				switch op {
				case "First":
					cur.First()
				case "Seek":
					cur.Seek([]byte("corrupt"))
				case "Next":
					// Starts at "corrupt" (lexicographically before "good").
					cur.Next()
				case "Last":
					// "good" is valid; stepping Prev hits "corrupt".
					k, _ := cur.Last()
					if string(k) != "good" {
						t.Fatalf("Last() = %q, want \"good\"", k)
					}

					cur.Prev()
				case "Prev":
					k, _ := cur.Seek([]byte("good"))
					if string(k) != "good" {
						t.Fatalf("Seek(good) = %q, want \"good\"", k)
					}

					cur.Prev()
				}

				return nil
			})
			if curErr == nil {
				t.Fatalf("ReadTransaction(entryCursor %s) error = nil, want storage error", op)
			}
		})
	}

	// 5. Missing key (ErrNotFound) must NOT latch an error.
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if val := bkt.Get([]byte("missing")); val != nil {
			t.Fatalf("Get(missing) = %q, want nil", val)
		}

		if val := bkt.Get([]byte("good")); string(val) != "inline" {
			t.Fatalf("Get(good) = %q, want \"inline\"", val)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction(missing + good) error = %v, want nil", err)
	}
}

func Test_ErrorLatch_NilTransactionGuards(t *testing.T) {
	var tx *Transaction
	tx.recordErr(errors.New("ignored"))
	if err := tx.latchedErr(); err != nil {
		t.Fatalf("nil Transaction.latchedErr() = %v, want nil", err)
	}
}

func Test_BucketCursor_ClosedTxLatchesErr(t *testing.T) {
	be, _ := openTestBackend(t)

	err := be.Transaction(func(tx backend.Transaction) error {
		rel, cErr := tx.GetOrCreateBucket([]byte("rel"))
		if cErr != nil {
			return cErr
		}

		child, subErr := rel.GetOrCreateBucket([]byte("c1"))
		if subErr != nil {
			return subErr
		}

		return child.Put([]byte("k"), []byte("v"))
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	var cur backend.Cursor
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		cur = tx.GetBucket([]byte("rel")).Cursor()
		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}

	if k, v := cur.First(); k != nil || v != nil {
		t.Fatalf("closed bucketCursor.First() = (%v, %v), want (nil, nil)", k, v)
	}

	if k, v := cur.Last(); k != nil || v != nil {
		t.Fatalf("closed bucketCursor.Last() = (%v, %v), want (nil, nil)", k, v)
	}
}

func Test_Backend_BulkReplace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bulk-replace")
	init := NewWithOpts(kdb.Options{VerifyValueChecksum: true})

	be, err := init.New(dir)
	if err != nil {
		t.Fatalf("New(%q) error = %v", dir, err)
	}

	kb, ok := be.(*Backend)
	if !ok {
		t.Fatalf("New(%q) returned %T, want *Backend", dir, be)
	}

	// Seed existing data that must be replaced.
	err = kb.Transaction(func(tx backend.Transaction) error {
		oldBkt, cErr := tx.GetOrCreateBucket([]byte("stale"))
		if cErr != nil {
			return cErr
		}

		return oldBkt.Put([]byte("old_key"), []byte("old_val"))
	})
	if err != nil {
		t.Fatalf("seed Transaction() error = %v", err)
	}

	extVal := bytes.Repeat([]byte("E"), 1024)
	err = kb.BulkReplace(func(tx backend.Transaction) error {
		entries, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		// Write keys out of order with both inline and external values.
		if putErr := entries.Put([]byte("k2"), extVal); putErr != nil {
			return putErr
		}

		if putErr := entries.Put([]byte("k1"), []byte("inline_1")); putErr != nil {
			return putErr
		}

		// Exercise GetBucket on both transaction and nested bucket.
		rel := tx.GetBucket([]byte("rel"))
		childA, cErr := rel.GetOrCreateBucket([]byte("a"))
		if cErr != nil {
			return cErr
		}

		if putErr := childA.Put([]byte("id1"), []byte("1")); putErr != nil {
			return putErr
		}

		childB := rel.GetBucket([]byte("b"))
		return childB.Put([]byte("id2"), extVal)
	})
	if err != nil {
		t.Fatalf("BulkReplace() error = %v", err)
	}

	verify := func(t *testing.T, b backend.Backend) {
		t.Helper()

		readErr := b.ReadTransaction(func(tx backend.Transaction) error {
			// Stale data must be gone.
			if got := tx.GetBucket([]byte("stale")).Get([]byte("old_key")); got != nil {
				t.Fatalf("stale Get(old_key) = %q, want nil", got)
			}

			entries := tx.GetBucket([]byte("entries"))
			if got := entries.Get([]byte("k1")); !bytes.Equal(got, []byte("inline_1")) {
				t.Fatalf("Get(k1) = %q, want %q", got, "inline_1")
			}

			if got := entries.Get([]byte("k2")); !bytes.Equal(got, extVal) {
				t.Fatalf("Get(k2) len = %d, want %d", len(got), len(extVal))
			}

			// Verify entry cursor order.
			cur := entries.Cursor()
			k, v := cur.First()
			if string(k) != "k1" || string(v) != "inline_1" {
				t.Fatalf("entries Cursor().First() = (%q, %q), want (\"k1\", \"inline_1\")", k, v)
			}

			k, v = cur.Next()
			if string(k) != "k2" || !bytes.Equal(v, extVal) {
				t.Fatalf("entries Cursor().Next() = (%q, len=%d), want (\"k2\", len=%d)", k, len(v), len(extVal))
			}

			if k, v = cur.Next(); k != nil || v != nil {
				t.Fatalf("entries Cursor().Next() at end = (%q, %v), want (nil, nil)", k, v)
			}

			// Verify ForEach order.
			var seen []string
			if feErr := entries.ForEach(func(key, _ []byte) error {
				seen = append(seen, string(key))
				return nil
			}); feErr != nil {
				return feErr
			}

			if len(seen) != 2 || seen[0] != "k1" || seen[1] != "k2" {
				t.Fatalf("ForEach keys = %v, want [k1 k2]", seen)
			}

			// Verify nested bucket cursor and values.
			rel := tx.GetBucket([]byte("rel"))
			rcur := rel.Cursor()
			if rk, rv := rcur.First(); string(rk) != "a" || rv != nil {
				t.Fatalf("rel Cursor().First() = (%q, %v), want (\"a\", nil)", rk, rv)
			}

			if rk, rv := rcur.Next(); string(rk) != "b" || rv != nil {
				t.Fatalf("rel Cursor().Next() = (%q, %v), want (\"b\", nil)", rk, rv)
			}

			if got := rel.GetBucket([]byte("a")).Get([]byte("id1")); string(got) != "1" {
				t.Fatalf("rel/a Get(id1) = %q, want \"1\"", got)
			}

			if got := rel.GetBucket([]byte("b")).Get([]byte("id2")); !bytes.Equal(got, extVal) {
				t.Fatalf("rel/b Get(id2) len = %d, want %d", len(got), len(extVal))
			}

			return nil
		})
		if readErr != nil {
			t.Fatalf("ReadTransaction() error = %v", readErr)
		}
	}

	verify(t, kb)

	if err = kb.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reopened, err := init.New(dir)
	if err != nil {
		t.Fatalf("reopen New(%q) error = %v", dir, err)
	}

	t.Cleanup(func() {
		_ = reopened.Close()
	})

	verify(t, reopened)
}

func Test_Backend_BulkReplaceWithOptions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bulk-replace-opts")
	init := NewWithOpts(kdb.Options{VerifyValueChecksum: true})

	be, err := init.New(dir)
	if err != nil {
		t.Fatalf("New(%q) error = %v", dir, err)
	}

	kb := be.(*Backend)

	const count = 200
	extVal := bytes.Repeat([]byte("X"), 512)

	// Small sort buffer forces spilling sorted runs to disk.
	err = kb.BulkReplaceWithOptions(kdb.BulkOptions{SortBufferBytes: 4096}, func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("items"))
		if cErr != nil {
			return cErr
		}

		for i := count - 1; i >= 0; i-- {
			key := []byte(fmt.Sprintf("item_%04d", i))
			val := []byte(fmt.Sprintf("val_%04d", i))
			if i%10 == 0 {
				val = extVal
			}

			if putErr := bkt.Put(key, val); putErr != nil {
				return putErr
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("BulkReplaceWithOptions() error = %v", err)
	}

	if err = kb.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reopened, err := init.New(dir)
	if err != nil {
		t.Fatalf("reopen New(%q) error = %v", dir, err)
	}

	t.Cleanup(func() {
		_ = reopened.Close()
	})

	err = reopened.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("items"))
		seen := 0
		if feErr := bkt.ForEach(func(key, value []byte) error {
			wantKey := fmt.Sprintf("item_%04d", seen)
			if string(key) != wantKey {
				t.Fatalf("ForEach[%d] key = %q, want %q", seen, key, wantKey)
			}

			if seen%10 == 0 {
				if !bytes.Equal(value, extVal) {
					t.Fatalf("ForEach[%d] external value len = %d, want %d", seen, len(value), len(extVal))
				}
			} else {
				wantVal := fmt.Sprintf("val_%04d", seen)
				if string(value) != wantVal {
					t.Fatalf("ForEach[%d] value = %q, want %q", seen, value, wantVal)
				}
			}

			seen++
			return nil
		}); feErr != nil {
			return feErr
		}

		if seen != count {
			t.Fatalf("ForEach count = %d, want %d", seen, count)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Backend_BulkReplace_EmptyWipesData(t *testing.T) {
	be, _ := openTestBackend(t)
	kb := be.(*Backend)

	err := kb.Transaction(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		return bkt.Put([]byte("k1"), []byte("v1"))
	})
	if err != nil {
		t.Fatalf("seed Transaction() error = %v", err)
	}

	if err = kb.BulkReplace(func(backend.Transaction) error {
		return nil
	}); err != nil {
		t.Fatalf("empty BulkReplace() error = %v", err)
	}

	err = kb.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if got := bkt.Get([]byte("k1")); got != nil {
			t.Fatalf("Get(k1) after empty BulkReplace = %q, want nil", got)
		}

		if k, v := bkt.Cursor().First(); k != nil || v != nil {
			t.Fatalf("Cursor().First() after empty BulkReplace = (%q, %q), want (nil, nil)", k, v)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Backend_BulkReplace_ErrorPreservesData(t *testing.T) {
	be, _ := openTestBackend(t)
	kb := be.(*Backend)

	err := kb.Transaction(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		return bkt.Put([]byte("keep"), []byte("original"))
	})
	if err != nil {
		t.Fatalf("seed Transaction() error = %v", err)
	}

	sentinel := errors.New("abort bulk load")
	err = kb.BulkReplace(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		if putErr := bkt.Put([]byte("new"), []byte("uncommitted")); putErr != nil {
			return putErr
		}

		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("BulkReplace() error = %v, want %v", err, sentinel)
	}

	err = kb.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries"))
		if got := bkt.Get([]byte("keep")); string(got) != "original" {
			t.Fatalf("Get(keep) = %q, want \"original\"", got)
		}

		if got := bkt.Get([]byte("new")); got != nil {
			t.Fatalf("Get(new) = %q, want nil", got)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_Backend_BulkReplace_UnsupportedOperations(t *testing.T) {
	be, _ := openTestBackend(t)
	kb := be.(*Backend)

	err := kb.Transaction(func(tx backend.Transaction) error {
		bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		return bkt.Put([]byte("keep"), []byte("original"))
	})
	if err != nil {
		t.Fatalf("seed Transaction() error = %v", err)
	}

	tests := []struct {
		name string
		fn   func(tx backend.Transaction) error
	}{
		{
			name: "tx.DeleteBucket",
			fn: func(tx backend.Transaction) error {
				return tx.DeleteBucket([]byte("entries"))
			},
		},
		{
			name: "bucket.Get_latches_and_aborts",
			fn: func(tx backend.Transaction) error {
				bkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
				if cErr != nil {
					return cErr
				}

				if val := bkt.Get([]byte("keep")); val != nil {
					t.Fatalf("bulk Get() = %q, want nil", val)
				}

				if putErr := bkt.Put([]byte("k"), []byte("v")); !errors.Is(putErr, ErrBulkWriteOnly) {
					t.Fatalf("Put() after latched Get = %v, want %v", putErr, ErrBulkWriteOnly)
				}

				if _, topErr := tx.GetOrCreateBucket([]byte("other")); !errors.Is(topErr, ErrBulkWriteOnly) {
					t.Fatalf("tx.GetOrCreateBucket() after latched Get = %v, want %v", topErr, ErrBulkWriteOnly)
				}

				if _, subErr := bkt.GetOrCreateBucket([]byte("sub")); !errors.Is(subErr, ErrBulkWriteOnly) {
					t.Fatalf("bkt.GetOrCreateBucket() after latched Get = %v, want %v", subErr, ErrBulkWriteOnly)
				}

				// Returning nil must still abort with latched ErrBulkWriteOnly.
				return nil
			},
		},
		{
			name: "bucket.Cursor_latches_and_aborts",
			fn: func(tx backend.Transaction) error {
				bkt := tx.GetBucket([]byte("entries"))
				cur := bkt.Cursor()
				if k, v := cur.First(); k != nil || v != nil {
					t.Fatalf("bulk Cursor().First() = (%v, %v), want (nil, nil)", k, v)
				}

				// Returning nil must still abort with latched ErrBulkWriteOnly.
				return nil
			},
		},
		{
			name: "bucket.Delete",
			fn: func(tx backend.Transaction) error {
				return tx.GetBucket([]byte("entries")).Delete([]byte("keep"))
			},
		},
		{
			name: "bucket.DeleteBucket",
			fn: func(tx backend.Transaction) error {
				return tx.GetBucket([]byte("entries")).DeleteBucket([]byte("sub"))
			},
		},
		{
			name: "bucket.ForEach",
			fn: func(tx backend.Transaction) error {
				return tx.GetBucket([]byte("entries")).ForEach(func(_, _ []byte) error {
					return nil
				})
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bulkErr := kb.BulkReplace(tc.fn)
			if !errors.Is(bulkErr, ErrBulkWriteOnly) {
				t.Fatalf("BulkReplace(%s) error = %v, want %v", tc.name, bulkErr, ErrBulkWriteOnly)
			}
		})
	}

	// Verify original data was preserved across all aborted BulkReplace calls.
	err = kb.ReadTransaction(func(tx backend.Transaction) error {
		if got := tx.GetBucket([]byte("entries")).Get([]byte("keep")); string(got) != "original" {
			t.Fatalf("Get(keep) = %q, want \"original\"", got)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v", err)
	}
}

func Test_BulkTransaction_NilGuards(t *testing.T) {
	var tx *bulkTransaction
	tx.recordErr(ErrBulkWriteOnly)
	if err := tx.latchedErr(); err != nil {
		t.Fatalf("nil bulkTransaction.latchedErr() = %v, want nil", err)
	}
}

func Test_Backend_BulkReplace_Closed(t *testing.T) {
	be, _ := openTestBackend(t)
	kb := be.(*Backend)

	if err := kb.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	err := kb.BulkReplace(func(backend.Transaction) error {
		return nil
	})
	if !errors.Is(err, kdb.ErrClosed) {
		t.Fatalf("BulkReplace() on closed backend error = %v, want %v", err, kdb.ErrClosed)
	}

	err = kb.BulkReplaceWithOptions(kdb.BulkOptions{SortBufferBytes: 4096}, func(backend.Transaction) error {
		return nil
	})
	if !errors.Is(err, kdb.ErrClosed) {
		t.Fatalf("BulkReplaceWithOptions() on closed backend error = %v, want %v", err, kdb.ErrClosed)
	}
}

func Test_Backend_ReadWrite(t *testing.T) {
	be, _ := openTestBackend(t, kdb.Options{VerifyValueChecksum: true})
	kb := be.(*Backend)

	inlineVal := []byte("inline-stream-val")
	externalVal := bytes.Repeat([]byte("S"), 1024)

	if err := kb.Write([]byte("inline"), func(w io.Writer) error {
		_, err := w.Write(inlineVal)
		return err
	}); err != nil {
		t.Fatalf("Backend.Write(inline) error = %v", err)
	}

	if err := kb.Write([]byte("external"), func(w io.Writer) error {
		_, err := w.Write(externalVal)
		return err
	}); err != nil {
		t.Fatalf("Backend.Write(external) error = %v", err)
	}

	for _, tc := range []struct {
		name string
		key  []byte
		want []byte
	}{
		{name: "inline", key: []byte("inline"), want: inlineVal},
		{name: "external", key: []byte("external"), want: externalVal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := kb.Read(tc.key, func(r io.ReadSeeker) error {
				got, readErr := io.ReadAll(r)
				if readErr != nil {
					return readErr
				}

				if !bytes.Equal(got, tc.want) {
					t.Fatalf("Backend.Read(%q) = %d bytes, want %d bytes", tc.key, len(got), len(tc.want))
				}

				if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
					return seekErr
				}

				gotAgain, readErr := io.ReadAll(r)
				if readErr != nil {
					return readErr
				}

				if !bytes.Equal(gotAgain, tc.want) {
					t.Fatalf("Backend.Read(%q) after Seek = %d bytes, want %d bytes", tc.key, len(gotAgain), len(tc.want))
				}

				return nil
			})
			if err != nil {
				t.Fatalf("Backend.Read(%q) error = %v", tc.key, err)
			}
		})
	}

	if err := kb.Read([]byte("missing"), func(io.ReadSeeker) error {
		t.Fatal("Backend.Read(missing) invoked callback")
		return nil
	}); !errors.Is(err, kdb.ErrNotFound) {
		t.Fatalf("Backend.Read(missing) error = %v, want %v", err, kdb.ErrNotFound)
	}

	if err := kb.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if err := kb.Read([]byte("inline"), func(io.ReadSeeker) error {
		return nil
	}); !errors.Is(err, kdb.ErrClosed) {
		t.Fatalf("Backend.Read() after Close() error = %v, want %v", err, kdb.ErrClosed)
	}

	if err := kb.Write([]byte("inline"), func(w io.Writer) error {
		_, err := w.Write(inlineVal)
		return err
	}); !errors.Is(err, kdb.ErrClosed) {
		t.Fatalf("Backend.Write() after Close() error = %v, want %v", err, kdb.ErrClosed)
	}
}

func Test_Bucket_ReadWrite(t *testing.T) {
	be, _ := openTestBackend(t, kdb.Options{VerifyValueChecksum: true})

	inlineVal := []byte("bucket-inline-val")
	externalVal := bytes.Repeat([]byte("B"), 1024)
	nestedVal := bytes.Repeat([]byte("N"), 768)

	readAll := func(t *testing.T, bkt *Bucket, key []byte) (got []byte) {
		t.Helper()

		err := bkt.Read(key, func(r io.ReadSeeker) error {
			var readErr error
			got, readErr = io.ReadAll(r)
			return readErr
		})
		if err != nil {
			t.Fatalf("Bucket.Read(%q) error = %v", key, err)
		}

		return got
	}

	// Write inline, external, and nested values and verify read-your-own-writes in the same Transaction.
	err := be.Transaction(func(tx backend.Transaction) error {
		rawEntries, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		entries := rawEntries.(*Bucket)
		if wErr := entries.Write([]byte("inline"), func(w io.Writer) error {
			_, err := w.Write(inlineVal)
			return err
		}); wErr != nil {
			return wErr
		}

		if wErr := entries.Write([]byte("external"), func(w io.Writer) error {
			_, err := w.Write(externalVal)
			return err
		}); wErr != nil {
			return wErr
		}

		if got := readAll(t, entries, []byte("inline")); !bytes.Equal(got, inlineVal) {
			t.Fatalf("RYOW inline = %q, want %q", got, inlineVal)
		}

		if got := readAll(t, entries, []byte("external")); !bytes.Equal(got, externalVal) {
			t.Fatalf("RYOW external len = %d, want %d", len(got), len(externalVal))
		}

		rawNested, nErr := entries.GetOrCreateBucket([]byte("nested"))
		if nErr != nil {
			return nErr
		}

		nested := rawNested.(*Bucket)
		if wErr := nested.Write([]byte("deep"), func(w io.Writer) error {
			_, err := w.Write(nestedVal)
			return err
		}); wErr != nil {
			return wErr
		}

		if got := readAll(t, nested, []byte("deep")); !bytes.Equal(got, nestedVal) {
			t.Fatalf("RYOW nested len = %d, want %d", len(got), len(nestedVal))
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Transaction() error = %v", err)
	}

	// Verify committed reads, missing key error mapping, nil callback on missing key,
	// caller callback errors not latching, and ReadTransaction write rejection.
	callerErr := errors.New("caller callback error")
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		entries := tx.GetBucket([]byte("entries")).(*Bucket)
		if got := readAll(t, entries, []byte("inline")); !bytes.Equal(got, inlineVal) {
			t.Fatalf("committed inline = %q, want %q", got, inlineVal)
		}

		if got := readAll(t, entries, []byte("external")); !bytes.Equal(got, externalVal) {
			t.Fatalf("committed external len = %d, want %d", len(got), len(externalVal))
		}

		nested := entries.GetBucket([]byte("nested")).(*Bucket)
		if got := readAll(t, nested, []byte("deep")); !bytes.Equal(got, nestedVal) {
			t.Fatalf("committed nested len = %d, want %d", len(got), len(nestedVal))
		}

		missingErr := entries.Read([]byte("missing"), func(io.ReadSeeker) error {
			t.Fatal("Bucket.Read(missing) invoked callback")
			return nil
		})
		if !errors.Is(missingErr, kdb.ErrNotFound) || !errors.Is(missingErr, os.ErrNotExist) {
			t.Fatalf("Bucket.Read(missing) error = %v, want both ErrNotFound and os.ErrNotExist", missingErr)
		}

		nilFnMissingErr := entries.Read([]byte("missing"), nil)
		if !errors.Is(nilFnMissingErr, kdb.ErrNotFound) || !errors.Is(nilFnMissingErr, os.ErrNotExist) {
			t.Fatalf("Bucket.Read(missing, nil) error = %v, want both ErrNotFound and os.ErrNotExist", nilFnMissingErr)
		}

		if nilFnHitErr := entries.Read([]byte("inline"), nil); nilFnHitErr != nil {
			t.Fatalf("Bucket.Read(inline, nil) error = %v, want nil", nilFnHitErr)
		}

		fnErr := entries.Read([]byte("inline"), func(io.ReadSeeker) error {
			return callerErr
		})
		if !errors.Is(fnErr, callerErr) {
			t.Fatalf("Bucket.Read(callerErr) error = %v, want %v", fnErr, callerErr)
		}

		writeErr := entries.Write([]byte("ro"), func(w io.Writer) error {
			_, err := w.Write([]byte("nope"))
			return err
		})
		if !errors.Is(writeErr, kdb.ErrTxNotWritable) {
			t.Fatalf("ReadTransaction Bucket.Write() error = %v, want %v", writeErr, kdb.ErrTxNotWritable)
		}

		// Returning nil must succeed: neither missing key nor caller callback error should have latched.
		return nil
	})
	if err != nil {
		t.Fatalf("ReadTransaction() error = %v, want nil", err)
	}
}

func Test_Bucket_ReadWrite_CorruptValueLogLatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "corrupt-stream-vlog")
	init := NewWithOpts(kdb.Options{
		VerifyValueChecksum: true,
		DisableAutoCompact:  true,
	})

	be, err := init.New(dir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	largeVal := bytes.Repeat([]byte("C"), 512)
	err = be.Transaction(func(tx backend.Transaction) error {
		rawBkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		bkt := rawBkt.(*Bucket)
		return bkt.Write([]byte("corrupt"), func(w io.Writer) error {
			_, err := w.Write(largeVal)
			return err
		})
	})
	if err != nil {
		t.Fatalf("setup Transaction() error = %v", err)
	}

	if err = be.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Corrupt values.log on disk so reading "corrupt" fails with a storage error.
	vlogPath := findStoreFile(t, dir, "values.log")
	data, err := os.ReadFile(vlogPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", vlogPath, err)
	}

	for i := range data {
		data[i] ^= 0xff
	}

	if err = os.WriteFile(vlogPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", vlogPath, err)
	}

	be, err = init.New(dir)
	if err != nil {
		t.Fatalf("reopen New() error = %v", err)
	}

	t.Cleanup(func() {
		_ = be.Close()
	})

	// 1. Bucket.Read on corrupted values.log latches and propagates the storage error
	//    even when the transaction callback ignores it and returns nil.
	var directReadErr error
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		bkt := tx.GetBucket([]byte("entries")).(*Bucket)
		directReadErr = bkt.Read([]byte("corrupt"), func(r io.ReadSeeker) error {
			_, readErr := io.ReadAll(r)
			return readErr
		})
		return nil
	})
	if directReadErr == nil {
		t.Fatal("Bucket.Read(corrupt) error = nil, want storage error")
	}

	if err == nil {
		t.Fatal("ReadTransaction(Bucket.Read corrupt) error = nil, want latched storage error")
	}

	// 2. Bucket.Write fails fast with the latched error after a corrupted read
	//    and does not overwrite the corrupted entry.
	err = be.Transaction(func(tx backend.Transaction) error {
		rawBkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		bkt := rawBkt.(*Bucket)
		if rErr := bkt.Read([]byte("corrupt"), func(r io.ReadSeeker) error {
			_, readErr := io.ReadAll(r)
			return readErr
		}); rErr == nil {
			t.Fatal("Bucket.Read(corrupt) in Transaction = nil, want storage error")
		}

		writeCalled := false
		wErr := bkt.Write([]byte("corrupt"), func(w io.Writer) error {
			writeCalled = true
			_, err := w.Write([]byte("overwritten"))
			return err
		})
		if wErr == nil {
			t.Fatal("Bucket.Write() after latched read error = nil, want latched error")
		}

		if writeCalled {
			t.Fatal("Bucket.Write() invoked callback after latched read error")
		}

		return nil
	})
	if err == nil {
		t.Fatal("Transaction() after latched Bucket.Read error = nil, want latched storage error")
	}

	// 3. Bucket.Write also fails fast after a latched Bucket.Get error.
	err = be.Transaction(func(tx backend.Transaction) error {
		rawBkt, cErr := tx.GetOrCreateBucket([]byte("entries"))
		if cErr != nil {
			return cErr
		}

		bkt := rawBkt.(*Bucket)
		if val := bkt.Get([]byte("corrupt")); val != nil {
			t.Fatalf("Get(corrupt) = %q, want nil", val)
		}

		if wErr := bkt.Write([]byte("other"), func(w io.Writer) error {
			_, err := w.Write([]byte("should-not-write"))
			return err
		}); wErr == nil {
			t.Fatal("Bucket.Write() after latched Get error = nil, want latched error")
		}

		return nil
	})
	if err == nil {
		t.Fatal("Transaction() after latched Get error = nil, want latched storage error")
	}
}

func Benchmark_Bucket_Cursor_Seek_8192(b *testing.B) {
	const childCount = 8192

	dir := filepath.Join(b.TempDir(), "bench")
	be, err := New().New(dir)
	if err != nil {
		b.Fatalf("New(%q) error = %v", dir, err)
	}

	b.Cleanup(func() {
		_ = be.Close()
	})

	err = be.Transaction(func(tx backend.Transaction) error {
		rel, createErr := tx.GetOrCreateBucket([]byte("rel"))
		if createErr != nil {
			return createErr
		}

		for i := range childCount {
			child, cErr := rel.GetOrCreateBucket([]byte(fmt.Sprintf("b%05d", i)))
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
		b.Fatalf("setup Transaction() error = %v", err)
	}

	target := []byte("b04096")
	err = be.ReadTransaction(func(tx backend.Transaction) error {
		rel := tx.GetBucket([]byte("rel"))

		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			k, _ := rel.Cursor().Seek(target)
			if !bytes.Equal(k, target) {
				b.Fatalf("Seek(%q) = %q, want %q", target, k, target)
			}
		}

		return nil
	})
	if err != nil {
		b.Fatalf("ReadTransaction() error = %v", err)
	}
}
