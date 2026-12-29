package main

import (
	"fmt"
	"strings"
)

func findDuplicate(paths []string) [][]string {
	h := map[string][]string{}

	for _, path := range paths {
		fields := strings.Fields(path)
		if len(fields) <= 1 {
			continue
		}

		dir := fields[0]
		files := fields[1:]
		for _, file := range files {
			name, rest, _ := strings.Cut(file, "(")
			content := strings.TrimSuffix(rest, ")")
			fullPath := dir + "/" + name
			h[content] = append(h[content], fullPath)
		}
	}

	res := [][]string{}
	for _, group := range h {
		if len(group) > 1 {
			res = append(res, group)
		}
	}

	return res
}

func main() {
	in := []string{
		"root/a 1.txt(abcd) 2.txt(efgh)",
		"root/c 3.txt(abcd)", "root/c/d 4.txt(efgh)",
		"root 4.txt(efgh)",
	}
	fmt.Println(findDuplicate(in))
}
