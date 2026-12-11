package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
)

type rotatingFile struct {
	path string
	f    *os.File
}

func openRotating(path string) (*rotatingFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return nil, err
	}
	return &rotatingFile{path: path, f: f}, nil
}

func (r *rotatingFile) Read(p []byte) (int, error) {
	n, err := r.f.Read(p)
	if n > 0 || err != io.EOF {
		return n, err
	}

	switched, err := r.checkRotation()
	if err != nil {
		return 0, err
	}
	if !switched {
		return 0, io.EOF
	}

	return r.f.Read(p)
}

func (r *rotatingFile) checkRotation() (bool, error) {
	opened, err := r.f.Stat()
	if err != nil {
		return false, err
	}
	named, err := os.Stat(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if os.SameFile(opened, named) {
		pos, err := r.f.Seek(0, io.SeekCurrent)
		if err != nil {
			return false, err
		}
		if named.Size() >= pos {
			return false, nil
		}
		if _, err := r.f.Seek(0, io.SeekStart); err != nil {
			return false, err
		}
		return true, nil
	}

	nf, err := os.Open(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	r.f.Close()
	r.f = nf
	return true, nil
}

func (r *rotatingFile) Close() error {
	return r.f.Close()
}
