A bounded worker pool that fetches URLs: n workers share one jobs channel.

# Sizing it for 10 million URLs on Linux

Short answer: on a 16 vCPU machine, about 3,000 workers is the useful
maximum, and the run takes about 80 minutes.

These are estimates, measured on an M-series Mac with 1,500 sites from the
Tranco list. The averages include sites that failed (about a third):

  - 6 ms of CPU per URL, including TLS, redirects and unzipping. Assumed to be
    the same on Linux: a cloud vCPU is slower than an Apple core, but Linux
    networking is cheaper. Measure it on the real machine first.
  - 1.4 s per URL. About 6% of the sites used up the 10 s timeout.
  - 37 KB received per URL, compressed.
  - 250 KB of memory per worker.

# How n is calculated

1. How fast can the machine go?

CPU: each vCPU gives you 1 second (1,000 ms) of computing time per second, so
16 give you 16,000 ms. One request uses 6 ms:

	16,000 ms / 6 ms = about 2,700 requests/s

Network: 10 Gbit/s is 1.25 GB per second. One URL is 37 KB:

	1,250,000 KB / 37 KB = about 34,000 requests/s

Every request needs both, so the lower number wins: 2,700 requests/s. The
network could carry more, but the CPU can't keep up.

2. How many workers does that take?

One worker handles one URL at a time, and each takes 1.4 s on
average, so it completes:

	1 / 1.4 = 0.71 requests/s

To reach 2,700 requests/s:

	2,700 / 0.71 = about 3,800 workers

Rounded down to 3,000, to leave some CPU free. For other values of n:

	n       req/s   10M URLs   vCPUs busy   network
	  500     360   8 h         2           0.1 Gbit/s
	1,000     710   4 h         4           0.2 Gbit/s
	3,000   2,100   80 min     13           0.6 Gbit/s
	3,800   2,700   60 min     16 (full)    0.8 Gbit/s

# DNS

Before connecting to a new host, Go has to turn its name into an IP address. It
asks two questions, because a host can have two kinds of address and Go doesn't
know in advance which ones exist:

  - A: what is the IPv4 address?
  - AAAA: what is the IPv6 address?

At roughly 3,000 lookups per second, redirects included, that is about 6,000
queries/s.

A DNS provider can rate limit that. Google Public DNS allows about 1,500
queries/s per client IP, the AWS VPC resolver 1,024 packets/s per network
interface. Queries over the limit are dropped or refused, and Go reports
"i/o timeout" or "server misbehaving". To handle it:

- Run a caching resolver such as Unbound on the same machine and point
  /etc/resolv.conf at it. Let it query the authoritative servers itself. If
  it forwards to the provider, the provider's limit still applies. It needs
  CPU too.
- Collect URLs whose lookup failed and retry them later, with backoff.

# File descriptors

One per connection, plus up to two more during a DNS lookup: 10,000 at most.
Go raises the soft limit (often 1,024) to the hard limit at startup, but it
cannot go above the hard limit. That is often 524,288. Use "ulimit -Hn", to check.

# Memory

- Workers: 3,000 * 250 KB = 750 MB, plus kernel socket buffers. Plan for
  2 GB.
- URLs and results are streamed, so memory does not grow with their number.
  Holding all 10M of them would add roughly 1.5 GB.

# Network and disk

About 0.6 Gbit/s, 370 GB in total. No disk I/O, because bodies are discarded.
Saving them uncompressed would take about 1.6 TB.

# Kernel settings

Closed connections stay in the conntrack table for about 2 minutes and DNS
queries for about 30 seconds. That is about 540,000 entries, while the
default maximum is often 262,144. When the table is full, new connections are
dropped. This applies only if a firewall, Docker or Kubernetes uses conntrack.

  net.netfilter.nf_conntrack_max = 1048576
  net.ipv4.ip_local_port_range = 1024 65535

The port range is a precaution: ports run out per destination, and here the
destinations differ. A NAT gateway in front of the machine has its own limits.
