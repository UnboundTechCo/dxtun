// Package socket reads from the system's sockets. A reader that waits holds no
// buffer, so hundreds of quiet connections cost next to nothing.
package socket

import "sync"

// Buffers are buffers of one size that connections share.
type Buffers struct {
	pool sync.Pool
	size int
}

// NewBuffers makes a store of buffers of size bytes.
func NewBuffers(size int) *Buffers {
	b := &Buffers{size: size}
	b.pool.New = func() any {
		buffer := make([]byte, size)
		return &buffer
	}
	return b
}

// Take gives a buffer. What is in it is left over from before.
func (b *Buffers) Take() *[]byte {
	return b.pool.Get().(*[]byte)
}

// Return takes a buffer back.
func (b *Buffers) Return(buffer *[]byte) {
	if buffer != nil && cap(*buffer) >= b.size {
		*buffer = (*buffer)[:b.size]
		b.pool.Put(buffer)
	}
}
