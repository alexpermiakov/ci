package main

import (
	"fmt"
	"io"
	"sync"
)

type myReader struct{}

func (mr *myReader) Read([]byte) (int, error) {
	return 0, nil
}

type myReader2 struct{}

func nilInterfaceGotcha() {
	var r *myReader
	var i io.Reader = r

	fmt.Println(r == nil)
	fmt.Println(i == nil)

	// static check:
	var _ io.Reader = &myReader{}
	//var _ io.Reader = &myReader2{} // missing method Read
}

func appendSliceGotcha() {
	base := make([]int, 3, 5) // len=3, cap=5, backing array has room
	base[0], base[1], base[2] = 1, 2, 3

	a := base[:2] // shares backing array, len=2, cap=5
	b := base[:2] // shares backing array, len=2, cap=5

	a = append(a, 99) // cap allows in-place write -> writes base[2]
	// b = append(b, 88)

	fmt.Println("base:", base) // [1 2 99]  <-- base[2] clobbered!
	fmt.Println("a:   ", a)    // [1 2 99]
	fmt.Println("b:   ", b)    // [1 2]     (len still 2, but base[2] is now 99)

	// // Now cross the capacity boundary:
	a = append(a, 100, 101, 102) // needs more than cap=5 -> reallocates
	a[0] = 777

	fmt.Println("base:", base) // [1 2 99]  <-- NOT affected; a now owns a new array
	fmt.Println("a:   ", a)    // [777 2 99 100 101 102]

	base2 := []int{1, 2}     // len=2, cap=2
	base2 = append(base2, 3) // makes len=3, cap=4 and c and d are fighting for the last slot for same array
	c := append(base2, 4)    // writes into the spare slot, use:  c:= append(slices.Clone(base2), 4)
	d := append(base2, 5)    // overwrites the same slot, use:  d:= append(slices.Clone(base2), 5)

	fmt.Println("base2: ", base2)
	fmt.Println("c: ", c)
	fmt.Println("d:", d)
}

func concurrentMapWriteGotcha() {
	m := map[int]int{}
	wg := sync.WaitGroup{}

	for g := range 10 {
		wg.Go(func() {
			for i := range 1000 {
				m[g*1000+i] = i // every goroutine has its own keys, still crashes
			}
		})
	}

	wg.Wait()
	fmt.Println("len:", len(m))
}

func concurrentMapWriteFixed() {
	m := map[int]int{}
	wg := sync.WaitGroup{}
	mu := sync.Mutex{}

	for g := range 10 {
		wg.Go(func() {
			for i := range 1000 {
				mu.Lock()
				m[g*1000+i] = i
				mu.Unlock()
			}
		})
	}

	wg.Wait()
	fmt.Println("len:", len(m))
}

func main() {
	//nilInterfaceGotcha()
	//appendSliceGotcha()
	//concurrentMapWriteGotcha()
	concurrentMapWriteFixed()
}
