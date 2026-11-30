#!/usr/bin/env bash
# Runs the benchmarks and prints the results as a readable table.
#
#   ./cmd/logq/bench.sh                # everything
#   ./cmd/logq/bench.sh Parse/small    # only benchmarks matching this pattern
set -euo pipefail
cd "$(dirname "$0")"

go test -run '^$' -bench "${1:-.}" -benchmem . | awk '
function duration(ns) {
	if (ns >= 1e9) return sprintf("%.2f s", ns / 1e9)
	if (ns >= 1e6) return sprintf("%.1f ms", ns / 1e6)
	if (ns >= 1e3) return sprintf("%.1f us", ns / 1e3)
	return sprintf("%.0f ns", ns)
}
function bytes(n) {
	if (n >= 1e9) return sprintf("%.2f GB", n / 1e9)
	if (n >= 1e6) return sprintf("%.1f MB", n / 1e6)
	if (n >= 1e3) return sprintf("%.1f KB", n / 1e3)
	return sprintf("%d B", n)
}
# Rounds to two significant digits: 608208264 -> ~610 million
function count(n) {
	if (n < 1e3) return sprintf("%d", n)
	n = sprintf("%.2g", n) + 0
	if (n >= 1e9) return "~" (n / 1e9) " billion"
	if (n >= 1e6) return "~" (n / 1e6) " million"
	return "~" (n / 1e3) " thousand"
}
BEGIN {
	row = "%-9s     %-12s     %-6s     %-13s     %-10s     %-15s     %s\n"
	printf row, "FILE SIZE", "PARSER", "RUNS", "AVG TIME/FILE", "THROUGHPUT", "TOTAL ALLOCATED", "HEAP ALLOCATIONS"
	line = sprintf("%109s", "")
	gsub(/ /, "-", line)
	print line
}
/^Benchmark.*ns\/op/ {
	split($1, name, "/")
	sub(/^.*=/, "", name[2])       # small=1MiB   -> 1MiB
	sub(/-[0-9]+$/, "", name[3])   # ReadBytes-12 -> ReadBytes

	# Separate the file sizes with a blank line.
	if (previous != "" && name[2] != previous) print ""
	previous = name[2]

	# After the name and run count, the fields are value/unit pairs.
	for (i = 3; i < NF; i += 2) value[$(i + 1)] = $i

	printf row, name[2], name[3], $2, duration(value["ns/op"]),
		sprintf("%.0f MB/s", value["MB/s"]), bytes(value["B/op"]), count(value["allocs/op"])
	fflush()
	next
}
# Hide the usual header and footer, but keep anything else, such as errors.
!/^(goos:|goarch:|pkg:|cpu:|PASS$|ok )/
'