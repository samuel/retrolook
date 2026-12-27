package main

import (
	"bufio"
	"context"
	"io"
)

// contextReader fails when the context is canceled, which stops a decoder that doesn't take a context.
type contextReader struct {
	ctx context.Context
	r   interface {
		io.Reader
		io.ByteReader
	}
}

func newContextReader(ctx context.Context, r io.Reader) *contextReader {
	return &contextReader{ctx: ctx, r: bufio.NewReader(r)}
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func (r *contextReader) ReadByte() (byte, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.ReadByte()
}
