package main

import (
	"cmp"
	"fmt"
	"slices"
)

type tval struct {
	value string
	t     int
}

type TimeMap struct {
	h map[string][]tval
}

func Constructor() TimeMap {
	return TimeMap{map[string][]tval{}}
}

func (this *TimeMap) Set(key string, value string, t int) {
	this.h[key] = append(this.h[key], tval{value, t})
}

func (this *TimeMap) Get(key string, t int) string {
	i, found := slices.BinarySearchFunc(this.h[key], tval{"", t}, func(a, b tval) int {
		return cmp.Compare(a.t, b.t)
	})

	if found {
		return this.h[key][i].value
	}

	if i == 0 {
		return ""
	}

	return this.h[key][i-1].value
}

func main() {
	obj := Constructor()
	obj.Set("key1", "value1", 1)
	param_2 := obj.Get("key1", 2)
	fmt.Println(param_2)
}
