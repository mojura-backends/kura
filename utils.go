package kura

import (
	"bytes"
	"sort"

	kdb "github.com/mojura/kura"
)

func deleteBucket(b *kdb.TxBucket) (err error) {
	if err = b.ScanBuckets(func(_ string, child *kdb.TxBucket) error {
		return deleteBucket(child)
	}); err != nil {
		return err
	}

	var keys [][]byte
	if keys, err = collectKeys(b); err != nil {
		return err
	}

	for _, k := range keys {
		if err = b.Delete(k); err != nil {
			return err
		}
	}

	return nil
}

func collectKeys(b *kdb.TxBucket) (keys [][]byte, err error) {
	var cur *kdb.Cursor
	if cur, err = b.Scan(nil, nil); err != nil {
		return nil, err
	}

	defer func() {
		_ = cur.Close()
	}()

	for cur.Next() {
		keys = append(keys, cur.Key())
	}

	if err = cur.Err(); err != nil {
		return nil, err
	}

	return keys, nil
}

func collectSortedChildBuckets(b *kdb.TxBucket) (children [][]byte, err error) {
	err = b.ScanBuckets(func(name string, _ *kdb.TxBucket) error {
		children = append(children, []byte(name))
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(children, func(i, j int) bool {
		return bytes.Compare(children[i], children[j]) < 0
	})

	return children, nil
}
