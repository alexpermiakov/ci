package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"time"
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

func goroutineLeakGotcha() {
	fmt.Println("before:", runtime.NumGoroutine()) // 1
		
	ch := make(chan int)
	go func() {
		ch <- 1
	}()

	time.Sleep(100 * time.Millisecond)
	fmt.Println("after: ", runtime.NumGoroutine()) // 2

	// prints every goroutine's stack, the stuck one is marked "(leaked)"
	pprof.Lookup("goroutineleak").WriteTo(os.Stdout, 2)
}

func deadlockGotcha() {
	ch := make(chan int)
	ch <- 1
	fmt.Println(<-ch)
}

func deadlockWorkersGotcha() {
	urls := []string{"a.com", "b.com", "c.com"}
	results := make(chan string)
	wg := sync.WaitGroup{}

	for _, url := range urls {
		wg.Go(func() {
			results <- "fetched " + url
		})
	}

	// wg.Wait() 
	// close(results)
	
	go func() {
		wg.Wait();
		close(results)
	}()

	for r := range results {
		fmt.Println(r)
	}
}

func syncOnceExample() {
	once := sync.Once{}
	wg := sync.WaitGroup{}

	for i := range 5 {
		once.Do(func () {
			fmt.Println("connecting to db...")
		})
		fmt.Printf("worker %d uses the connection\n", i)
	}

	wg.Wait()
}

func goroutinePanicGotcha() {
	go func() {
		panic("boom")
	}()

	time.Sleep(100 * time.Millisecond)
	fmt.Println("main is still alive") // never printed
}

var errNotReady = errors.New("not ready")

type pod struct {
	name     string
	restarts int
}

func checkPod(p *pod) error {
	if p.restarts > 3 {
		return fmt.Errorf("pod %s: %w", p.name, errNotReady)
	}
	return nil
}

func podQuiz() {
	pods := []*pod{{"api", 0}, {"db", 5}, {"web", 1}}

	// every pod restarts once
	for _, p := range pods {
		p.restarts++
	}

	// stop at the first bad pod
	var err error
	for _, p := range pods {
		err = checkPod(p);
		if err != nil {
			break
		}
	}

	// count 1000 parallel checks
	var checks atomic.Int64
	wg := sync.WaitGroup{}
	for range 1000 {
		wg.Go(func() {
			checks.Add(1)
		})
	}
	wg.Wait()

	fmt.Println("db restarts: ", pods[1].restarts)            // want: 6
	fmt.Println("err:         ", err)                         // want: pod db: not ready
	fmt.Println("is not ready:", errors.Is(err, errNotReady)) // want: true
	fmt.Println("checks:      ", checks.Load())               // want: 1000
}

func filter[T any](items []T, keep func(T) bool) []T {
	var out []T
	for _, item := range items {
		if keep(item) {
			out = append(out, item)
		}
	}
	return out
}

type list[T any] []T

func (l list[T]) filter(keep func(T) bool) list[T] {
	return filter(l, keep)
}

// a method with its own type parameter, needs Go 1.27
func (l list[T]) mapTo[R any](f func(T) R) []R {
	var out []R
	for _, item := range l {
		out = append(out, f(item))
	}
	return out
}

func genericsExample() {
	nums := []int{1, 2, 3, 4}
	even := filter(nums, func(n int) bool { return n%2 == 0 })
	fmt.Println("even:", even) // [2 4]

	pods := list[pod]{{"api", 0}, {"db", 5}, {"web", 1}}
	bad := pods.filter(func(p pod) bool { return p.restarts > 3 })
	names := bad.mapTo(func(p pod) string { return p.name })
	fmt.Println("bad pods:", names) // [db]
}

func main() {
	//nilInterfaceGotcha()
	//appendSliceGotcha()
	//concurrentMapWriteGotcha()
	//concurrentMapWriteFixed()
	//goroutineLeakGotcha()
	//deadlockGotcha()
	//deadlockWorkersGotcha()
	//syncOnceExample()
	//goroutinePanicGotcha()
	//podQuiz()
	genericsExample()
}
