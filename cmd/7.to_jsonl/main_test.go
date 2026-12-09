package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToJSONL(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{
			name: "array of objects",
			in:   "[\n  {\"id\": 1, \"name\": \"a\"},\n  {\"id\": 2, \"name\": \"<b>\"}\n]",
			want: "{\"id\":1,\"name\":\"a\"}\n{\"id\":2,\"name\":\"<b>\"}\n",
		},
		{
			name: "empty array",
			in:   "[]",
			want: "",
		},
		{
			name:    "not an array",
			in:      `{"id": 1}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "items.json")
			if err := os.WriteFile(path, []byte(tt.in), 0o644); err != nil {
				t.Fatal(err)
			}

			err := toJSONL(path)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("toJSONL: %v", err)
			}

			out := filepath.Join(dir, "items.jsonl")
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if fi, err := os.Stat(out); err != nil {
				t.Fatal(err)
			} else if fi.Mode().Perm() != 0o644 {
				t.Errorf("mode = %v, want -rw-r--r--", fi.Mode().Perm())
			}
			if string(got) != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}
