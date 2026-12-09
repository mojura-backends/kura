package kura

import (
	"bytes"
	"sort"
)

func newChildCursor(children [][]byte) (out *childCursor) {
	var c childCursor
	c.children = children
	c.idx = -1
	return &c
}

type childCursor struct {
	children [][]byte
	idx      int
}

// First moves the cursor to the first child bucket name.
func (c *childCursor) First() (key, value []byte) {
	if len(c.children) == 0 {
		c.idx = -1
		return nil, nil
	}

	c.idx = 0
	return c.children[0], nil
}

// Seek moves the cursor to the first child bucket name >= seekTo.
func (c *childCursor) Seek(seekTo []byte) (key, value []byte) {
	idx := sort.Search(len(c.children), func(i int) bool {
		return bytes.Compare(c.children[i], seekTo) >= 0
	})
	if idx >= len(c.children) {
		c.idx = len(c.children)
		return nil, nil
	}

	c.idx = idx
	return c.children[idx], nil
}

// Next moves the cursor to the next child bucket name.
func (c *childCursor) Next() (key, value []byte) {
	if c.idx+1 >= len(c.children) {
		c.idx = len(c.children)
		return nil, nil
	}

	c.idx++
	return c.children[c.idx], nil
}

// Prev moves the cursor to the previous child bucket name.
func (c *childCursor) Prev() (key, value []byte) {
	if c.idx <= 0 || c.idx >= len(c.children) {
		c.idx = -1
		return nil, nil
	}

	c.idx--
	return c.children[c.idx], nil
}

// Last moves the cursor to the last child bucket name.
func (c *childCursor) Last() (key, value []byte) {
	if len(c.children) == 0 {
		c.idx = -1
		return nil, nil
	}

	c.idx = len(c.children) - 1
	return c.children[c.idx], nil
}
