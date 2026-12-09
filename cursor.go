package kura

import (
	"bytes"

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
	data *kdb.TxBucket
	meta *kdb.TxBucket

	stream streamPair
	curKey []byte
	dir    cursorDir
}

// First moves the cursor to the first item in the bucket and returns its key and value.
func (c *Cursor) First() (key, value []byte) {
	c.reset()
	if err := c.stream.open(c.data, c.meta); err != nil {
		return nil, nil
	}

	c.dir = dirForward
	return c.advanceNext()
}

// Seek moves the cursor to the first item with key >= seekTo and returns its key and value.
func (c *Cursor) Seek(seekTo []byte) (key, value []byte) {
	c.reset()
	if err := c.stream.open(c.data, c.meta); err != nil {
		return nil, nil
	}

	c.stream.seek(seekTo)
	c.dir = dirForward
	return c.pickStream(-1)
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

		c.reverseToForward(c.curKey)
		c.dir = dirForward
		return c.pickStream(-1)

	default:
		if c.curKey == nil {
			return nil, nil
		}

		return c.advanceNext()
	}
}

// Last moves the cursor to the last item in the bucket and returns its key and value.
func (c *Cursor) Last() (key, value []byte) {
	c.reset()
	if err := c.stream.open(c.data, c.meta); err != nil {
		return nil, nil
	}

	c.stream.last()
	c.dir = dirBackward
	return c.pickStream(1)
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

		c.reverseToBackward(c.curKey)
		c.dir = dirBackward
		return c.pickStream(1)

	default:
		if c.curKey == nil {
			return nil, nil
		}

		return c.advancePrev()
	}
}

func (c *Cursor) reset() {
	c.stream.close()
	c.curKey = nil
	c.dir = dirNone
}

func (c *Cursor) advanceNext() (key, value []byte) {
	var ok bool
	if key, value, ok = c.stream.next(); !ok {
		c.curKey = nil
		return nil, nil
	}

	c.curKey = key
	return key, value
}

func (c *Cursor) advancePrev() (key, value []byte) {
	var ok bool
	if key, value, ok = c.stream.prev(); !ok {
		c.curKey = nil
		return nil, nil
	}

	c.curKey = key
	return key, value
}

func (c *Cursor) pickStream(wantSign int) (key, value []byte) {
	var ok bool
	if key, value, ok = c.stream.pick(wantSign); !ok {
		c.curKey = nil
		return nil, nil
	}

	c.curKey = key
	return key, value
}

func (c *Cursor) reverseToForward(target []byte) {
	c.stream.close()

	if cur, k, v, ok := seekAfter(c.data, target); ok {
		c.stream.dataCur = cur
		c.stream.dataKey = k
		c.stream.dataVal = v
		c.stream.dataValid = true
	}

	if cur, k, _, ok := seekAfter(c.meta, target); ok {
		c.stream.metaCur = cur
		c.stream.metaKey = k
		c.stream.metaValid = true
	}
}

func (c *Cursor) reverseToBackward(target []byte) {
	c.stream.close()

	if cur, k, v, ok := seekBefore(c.data, target); ok {
		c.stream.dataCur = cur
		c.stream.dataKey = k
		c.stream.dataVal = v
		c.stream.dataValid = true
	}

	if cur, k, _, ok := seekBefore(c.meta, target); ok {
		c.stream.metaCur = cur
		c.stream.metaKey = k
		c.stream.metaValid = true
	}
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
