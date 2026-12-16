package kura

import (
	"bytes"
	"errors"
	"fmt"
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
