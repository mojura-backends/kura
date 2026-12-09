package kura

import (
	"bytes"
	"sort"

	kdb "github.com/mojura/kura"
)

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
