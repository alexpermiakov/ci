package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type transaction struct {
	id     int
	name   string
	time   int
	amount int
	city   string
}

func str2Trn(id int, str string) transaction {
	parts := strings.Split(str, ",")
	name := parts[0]
	time, _ := strconv.Atoi(parts[1])
	amount, _ := strconv.Atoi(parts[2])
	city := parts[3]

	return transaction{id, name, time, amount, city}
}

func trn2Str(t transaction) string {
	return fmt.Sprintf("%s,%d,%d,%s", t.name, t.time, t.amount, t.city)
}

func invalidTransactions(transactions []string) []string {
	h := map[string][]transaction{}
	out := map[transaction]bool{}

	for i, it := range transactions {
		tr := str2Trn(i, it)

		if tr.amount > 1000 {
			out[tr] = true
		}

		h[tr.name] = append(h[tr.name], tr)
	}

	for _, trns := range h {
		slices.SortFunc(trns, func(a, b transaction) int {
			return cmp.Compare(a.time, b.time)
		})
	}

	for _, trns := range h {
		for i := 0; i < len(trns)-1; i++ {
			a := trns[i]
			for j := i + 1; j < len(trns) && trns[j].time-a.time <= 60; j++ {
				b := trns[j]
				if b.city != a.city {
					out[a] = true
					out[b] = true
				}
			}
		}
	}

	res := []string{}
	for k := range out {
		res = append(res, trn2Str(k))
	}

	return res
}

func main() {
	transactions := []string{"alice,20,800,mtv", "alice,50,100,mtv", "alice,51,100,frankfurt"}
	fmt.Println(invalidTransactions(transactions))
}
