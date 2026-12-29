package main

import (
	"reflect"
	"slices"
	"testing"
)

func TestFindDuplicate(t *testing.T) {
	in := []string{
		"root/a 1.txt(abcd) 2.txt(efgh)",
		"root/c 3.txt(abcd) unique.txt(xyz)",
		"root/empty",
		"root/c/d 4.txt(efgh)",
		"root 4.txt(efgh)",
	}
	want := [][]string{
		{"root/a/1.txt", "root/c/3.txt"},
		{"root/a/2.txt", "root/c/d/4.txt", "root/4.txt"},
	}

	got := findDuplicate(in)
	slices.SortFunc(got, slices.Compare)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("findDuplicate() = %v, want %v", got, want)
	}
}
