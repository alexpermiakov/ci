package main

// input:
//  1  cart 200
//  2  cart 500
//  3  auth 200
//  4                        ← empty line: skip
//  5  auth 200
//  6    search   503        ← spaces before, between and after: still valid
//  7  search 200
//  8  cart	200            ← a tab instead of a space: valid
//  9  pay 502
// 10  pay 500
// 11  pay 200
// 12  pay 200
// 13  pay 200
// 14  pay 200               ← ends with \r\n (invisible here): valid
// 15  zeta 200
// 16  cart                  ← 1 field: malformed
// 17  cart abc              ← status isn't a number: malformed
// 18  cart 200 extra        ← 3 fields: malformed
// 19  cart 99               ← status outside 100–599: malformed
// 20  cart 2OO              ← letter O, not zero: malformed

// output:
// service	requests	errors	err_pct
// search	2	1	50.00
// cart	3	1	33.33
// pay	6	2	33.33
// auth	2	0	0.00
// zeta	1	0	0.00
// malformed	5

func main() {

}
