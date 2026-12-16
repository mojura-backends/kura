package kura

type emptyCursor struct{}

// First returns (nil, nil) for an empty cursor.
func (emptyCursor) First() (key, value []byte) {
	return nil, nil
}

// Seek returns (nil, nil) for an empty cursor.
func (emptyCursor) Seek([]byte) (key, value []byte) {
	return nil, nil
}

// Next returns (nil, nil) for an empty cursor.
func (emptyCursor) Next() (key, value []byte) {
	return nil, nil
}

// Prev returns (nil, nil) for an empty cursor.
func (emptyCursor) Prev() (key, value []byte) {
	return nil, nil
}

// Last returns (nil, nil) for an empty cursor.
func (emptyCursor) Last() (key, value []byte) {
	return nil, nil
}
