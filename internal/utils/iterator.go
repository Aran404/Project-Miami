package utils

import (
	"sync"
)

type Iterator struct {
	Mutex    *sync.Mutex
	Index    int
	FileSize int
	Data     []string
}

func NewFromFile(path string) *Iterator {
	path = FindAbsolutePath(path)
	lines := ReadLines(path)
	return &Iterator{
		Data:     lines,
		FileSize: len(lines),
		Index:    0,
		Mutex:    &sync.Mutex{},
	}
}

func (in *Iterator) RemoveDupes() {
	in.Data = RemoveDupes(in.Data)
	in.FileSize = len(in.Data)
}

func (in *Iterator) Next() string {
	in.Mutex.Lock()
	defer in.Mutex.Unlock()

	if in.FileSize == 1 {
		return in.Data[0]
	}

	if in.Index >= in.FileSize {
		in.Index = 0
	}

	in.Index++
	return in.Data[in.Index-1]
}

func (in *Iterator) Remove(value string) bool {
	in.Mutex.Lock()
	defer in.Mutex.Unlock()

	for i, v := range in.Data {
		if v == value {
			in.Data = append(in.Data[:i], in.Data[i+1:]...)
			in.FileSize--

			if in.Index > i {
				in.Index--
			}
			if in.Index >= in.FileSize && in.FileSize > 0 {
				in.Index = 0
			}

			return true
		}
	}
	return false
}
