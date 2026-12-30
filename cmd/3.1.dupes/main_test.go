package main

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFind(t *testing.T) {
	long := strings.Repeat("x", 2*firstKB)

	tests := []struct {
		name  string
		files map[string]string
		want  []group
	}{
		{
			name:  "duplicates",
			files: map[string]string{"a/1.txt": "abc", "b/2.txt": "abc", "b/3.txt": "hello"},
			want:  []group{{size: 3, paths: []string{"a/1.txt", "b/2.txt"}}},
		},
		{
			name:  "same size, different content",
			files: map[string]string{"1.txt": "abc", "2.txt": "xyz"},
			want:  []group{},
		},
		{
			name:  "same first KB, different ending",
			files: map[string]string{"1.txt": long + "a", "2.txt": long + "b"},
			want:  []group{},
		},
		{
			name:  "three copies",
			files: map[string]string{"a/1.txt": "abc", "b/1.txt": "abc", "c/1.txt": "abc"},
			want:  []group{{size: 3, paths: []string{"a/1.txt", "b/1.txt", "c/1.txt"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for path, content := range tt.files {
				fsys[path] = &fstest.MapFile{Data: []byte(content)}
			}

			got, err := find(t.Context(), fsys)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
