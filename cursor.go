package kura

import (
	"bytes"
	"sort"

	kdb "github.com/mojura/kura"
)

type cursorDir uint8

const (
	dirNone cursorDir = iota
	dirForward
	dirBackward
)

// Cursor implements backend.Cursor over a Bucket's entries and child buckets.
type Cursor struct {
	b *kdb.TxBucket

	cur      *kdb.Cursor
	entryKey []byte
	entryVal []byte
	hasEntry bool

	children [][]byte
	childIdx int

	curKey []byte
	dir    cursorDir
}

// First moves the cursor to the first item in the bucket and returns its key and value.
func (c *Cursor) First() (key, value []byte) {
	if !c.initPosition() {
		return nil, nil
	}

	c.dir = dirForward
	c.childIdx = 0
	return c.advanceNext()
}

// Seek moves the cursor to the first item with key >= seekTo and returns its key and value.
func (c *Cursor) Seek(seekTo []byte) (key, value []byte) {
	if !c.initPosition() {
		return nil, nil
	}

	c.dir = dirForward
	c.stepEntry(func(cur *kdb.Cursor) bool { return cur.Seek(seekTo) })
	c.childIdx = sort.Search(len(c.children), func(i int) bool {
		return bytes.Compare(c.children[i], seekTo) >= 0
	})

	return c.pick(-1)
}

// Next moves the cursor to the next item and returns its key and value.
func (c *Cursor) Next() (key, value []byte) {
	switch c.dir {
	case dirNone:
		return c.First()

	case dirBackward:
		if c.curKey == nil {
			return nil, nil
		}

		c.dir = dirForward
		if len(c.children) == 0 {
			return c.advanceNext()
		}

		c.reverseToForward(c.curKey)
		return c.pick(-1)

	default:
		if c.curKey == nil {
			return nil, nil
		}

		return c.advanceNext()
	}
}

// Last moves the cursor to the last item in the bucket and returns its key and value.
func (c *Cursor) Last() (key, value []byte) {
	if !c.initPosition() {
		return nil, nil
	}

	c.dir = dirBackward
	c.stepEntry((*kdb.Cursor).Last)
	c.childIdx = len(c.children) - 1
	return c.pick(1)
}

// Prev moves the cursor to the previous item and returns its key and value.
func (c *Cursor) Prev() (key, value []byte) {
	switch c.dir {
	case dirNone:
		return nil, nil

	case dirForward:
		if c.curKey == nil {
			return nil, nil
		}

		c.dir = dirBackward
		if len(c.children) == 0 {
			return c.advancePrev()
		}

		c.reverseToBackward(c.curKey)
		return c.pick(1)

	default:
		if c.curKey == nil {
			return nil, nil
		}

		return c.advancePrev()
	}
}

func (c *Cursor) initPosition() (ok bool) {
	c.reset()

	var err error
	if c.children, err = collectSortedChildBuckets(c.b); err != nil {
		return false
	}

	if c.cur, err = c.b.Scan(nil, nil); err != nil {
		return false
	}

	return true
}

func (c *Cursor) reset() {
	c.closeCur()
	c.children = nil
	c.childIdx = 0
	c.curKey = nil
	c.dir = dirNone
}

func (c *Cursor) closeCur() {
	if c.cur != nil {
		_ = c.cur.Close()
		c.cur = nil
	}

	c.entryKey = nil
	c.entryVal = nil
	c.hasEntry = false
}

func (c *Cursor) stepEntry(fn func(*kdb.Cursor) bool) {
	if c.cur == nil {
		return
	}

	switch fn(c.cur) {
	case true:
		c.entryKey = c.cur.Key()
		c.entryVal = c.cur.Value()
		c.hasEntry = true
	default:
		c.closeCur()
	}
}

func (c *Cursor) advanceNext() (key, value []byte) {
	if len(c.children) == 0 {
		c.stepEntry((*kdb.Cursor).Next)
		if !c.hasEntry {
			c.curKey = nil
			return nil, nil
		}

		c.hasEntry = false
		c.curKey = c.entryKey
		return c.entryKey, c.entryVal
	}

	if !c.hasEntry {
		c.stepEntry((*kdb.Cursor).Next)
	}

	return c.pick(-1)
}

func (c *Cursor) advancePrev() (key, value []byte) {
	if len(c.children) == 0 {
		c.stepEntry((*kdb.Cursor).Prev)
		if !c.hasEntry {
			c.curKey = nil
			return nil, nil
		}

		c.hasEntry = false
		c.curKey = c.entryKey
		return c.entryKey, c.entryVal
	}

	if !c.hasEntry {
		c.stepEntry((*kdb.Cursor).Prev)
	}

	return c.pick(1)
}

func (c *Cursor) pick(wantSign int) (key, value []byte) {
	var (
		hasChild = c.childIdx >= 0 && c.childIdx < len(c.children)
		step     = -wantSign
	)

	switch {
	case !c.hasEntry && !hasChild:
		c.curKey = nil
		return nil, nil

	case !hasChild:
		c.hasEntry = false
		c.curKey = c.entryKey
		return c.entryKey, c.entryVal

	case !c.hasEntry:
		key = c.children[c.childIdx]
		c.childIdx += step
		c.curKey = key
		return key, nil

	default:
		switch bytes.Compare(c.entryKey, c.children[c.childIdx]) {
		case wantSign:
			c.hasEntry = false
			c.curKey = c.entryKey
			return c.entryKey, c.entryVal
		case -wantSign:
			key = c.children[c.childIdx]
			c.childIdx += step
			c.curKey = key
			return key, nil
		default:
			c.hasEntry = false
			c.childIdx += step
			c.curKey = c.entryKey
			return c.entryKey, c.entryVal
		}
	}
}

func (c *Cursor) reverseToForward(target []byte) {
	c.closeCur()
	if cur, k, v, ok := seekAfter(c.b, target); ok {
		c.cur = cur
		c.entryKey = k
		c.entryVal = v
		c.hasEntry = true
	}

	c.childIdx = sort.Search(len(c.children), func(i int) bool {
		return bytes.Compare(c.children[i], target) > 0
	})
}

func (c *Cursor) reverseToBackward(target []byte) {
	c.closeCur()
	if cur, k, v, ok := seekBefore(c.b, target); ok {
		c.cur = cur
		c.entryKey = k
		c.entryVal = v
		c.hasEntry = true
	}

	i := sort.Search(len(c.children), func(i int) bool {
		return bytes.Compare(c.children[i], target) >= 0
	})
	c.childIdx = i - 1
}

func seekAfter(bkt *kdb.TxBucket, target []byte) (cur *kdb.Cursor, key, val []byte, ok bool) {
	var err error
	if cur, err = bkt.Scan(nil, nil); err != nil {
		return nil, nil, nil, false
	}

	if !cur.Seek(target) {
		_ = cur.Close()
		return nil, nil, nil, false
	}

	if bytes.Equal(cur.KeyView(), target) && !cur.Next() {
		_ = cur.Close()
		return nil, nil, nil, false
	}

	return cur, cur.Key(), cur.Value(), true
}

func seekBefore(bkt *kdb.TxBucket, target []byte) (cur *kdb.Cursor, key, val []byte, ok bool) {
	var err error
	if cur, err = bkt.Scan(nil, nil); err != nil {
		return nil, nil, nil, false
	}

	if cur.Seek(target) {
		if !cur.Prev() {
			_ = cur.Close()
			return nil, nil, nil, false
		}

		return cur, cur.Key(), cur.Value(), true
	}

	_ = cur.Close()

	// All keys in bkt are < target (or bkt is empty); fall back to Last.
	if cur, err = bkt.Scan(nil, nil); err != nil {
		return nil, nil, nil, false
	}

	if !cur.Last() {
		_ = cur.Close()
		return nil, nil, nil, false
	}

	return cur, cur.Key(), cur.Value(), true
}
