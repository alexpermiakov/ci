//! Rust port of ../slo_report (Go), kept close to it function by function so
//! the two can be compared: per-service requests, error rate and p50/p99
//! latency from a JSONL access log, with the file split across threads.
//!
//! The code lives in this library so benches/run.rs can call run(); main.rs
//! is only the command line.

use std::borrow::Cow;
use std::collections::{HashMap, hash_map};
use std::fs::File;
use std::io::{self, BufRead, BufReader, Read, Seek, SeekFrom, Write};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::thread;

use serde::Deserialize;

const MAX_DUR_MS: usize = 60_000;
const MAX_LINE_LEN: usize = (1 << 20) + 2;
const RANGES_PER_WORKER: usize = 4;

struct Stat {
    requests: usize,
    errs: usize,
    count: Vec<usize>, // count[ms] = number of requests that took ms milliseconds
}

impl Stat {
    fn new() -> Self {
        Stat {
            requests: 0,
            errs: 0,
            count: vec![0; MAX_DUR_MS + 1],
        }
    }

    fn add(&mut self, status: i64, dur_ms: usize) {
        self.count[dur_ms] += 1;
        self.requests += 1;
        if status >= 500 {
            self.errs += 1;
        }
    }

    fn merge(&mut self, other: &Stat) {
        self.requests += other.requests;
        self.errs += other.errs;
        for (dst, c) in self.count.iter_mut().zip(&other.count) {
            *dst += c;
        }
    }

    // k = ⌈p·n/100⌉.
    fn percentile(&self, p: usize) -> usize {
        let k = (p * self.requests).div_ceil(100);
        let mut seen = 0;
        for (ms, &c) in self.count.iter().enumerate() {
            seen += c;
            if seen >= k {
                return ms;
            }
        }
        0
    }

    fn err_pct(&self) -> f64 {
        (self.errs * 100) as f64 / self.requests as f64
    }
}

#[derive(Default)]
struct Report {
    services: HashMap<String, Stat>,
    malformed: usize,
}

#[derive(Deserialize)]
struct Entry<'a> {
    #[serde(borrow)]
    service: Cow<'a, str>, // borrowed from the line, unless the name has escapes
    status: Option<i64>,
    dur_ms: Option<i64>,
}

impl Entry<'_> {
    /// Returns (status, dur_ms) if the entry is valid.
    fn checked(&self) -> Option<(i64, usize)> {
        let status = self.status.filter(|s| (100..600).contains(s))?;
        let dur_ms = self
            .dur_ms
            .filter(|d| (0..=MAX_DUR_MS as i64).contains(d))?;
        (!self.service.is_empty()).then_some((status, dur_ms as usize))
    }
}

/// Prints the report for the file in args[0] using `workers` threads and
/// returns the exit code.
pub fn run(
    args: &[String],
    workers: usize,
    stdout: &mut impl Write,
    stderr: &mut impl Write,
) -> u8 {
    if args.len() > 1 {
        let _ = writeln!(stderr, "usage: slo_report [file|-]");
        return 2;
    }

    match build_report(&args[0], workers).and_then(|rep| rep.print(stdout)) {
        Ok(()) => 0,
        Err(err) => {
            let _ = writeln!(stderr, "{err}");
            1
        }
    }
}

fn build_report(path: &str, workers: usize) -> io::Result<Report> {
    let file = File::open(path)?;
    let size = file.metadata()?.len();

    let ranges = workers * RANGES_PER_WORKER;
    let b = split_points(&file, size, ranges)?;

    // Index of the next range to process: the counterpart of Go's todo channel.
    let next = AtomicUsize::new(0);

    let reports = thread::scope(|s| {
        let handles: Vec<_> = (0..workers)
            .map(|_| {
                s.spawn(|| -> io::Result<Report> {
                    // A handle per worker: seeking moves the offset for everyone using a handle.
                    let mut f = File::open(path)?;
                    let mut rep = Report::default();
                    loop {
                        let r = next.fetch_add(1, Ordering::Relaxed);
                        if r >= ranges {
                            return Ok(rep);
                        }
                        f.seek(SeekFrom::Start(b[r]))?;
                        collect(BufReader::new((&f).take(b[r + 1] - b[r])), &mut rep)?;
                    }
                })
            })
            .collect();

        handles
            .into_iter()
            .map(|h| h.join().expect("worker panicked"))
            .collect::<io::Result<Vec<_>>>()
    })?;

    Ok(merge_reports(reports))
}

fn split_points(file: &File, size: u64, n: usize) -> io::Result<Vec<u64>> {
    let mut b = Vec::with_capacity(n + 1);
    b.push(0);

    let mut line = Vec::new();
    for i in 1..n {
        let raw = size * i as u64 / n as u64;
        let mut f = file; // &File can read and seek too
        f.seek(SeekFrom::Start(raw))?;
        line.clear();
        BufReader::new(f.take(size - raw)).read_until(b'\n', &mut line)?;
        b.push(raw + line.len() as u64);
    }

    b.push(size);
    Ok(b)
}

fn merge_reports(reports: Vec<Report>) -> Report {
    let mut rep = Report::default();

    for report in reports {
        rep.malformed += report.malformed;
        for (name, s) in report.services {
            match rep.services.entry(name) {
                hash_map::Entry::Vacant(e) => {
                    e.insert(s);
                }
                hash_map::Entry::Occupied(mut e) => e.get_mut().merge(&s),
            }
        }
    }

    rep
}

fn collect(mut r: impl BufRead, rep: &mut Report) -> io::Result<()> {
    let mut buf = Vec::new();

    loop {
        buf.clear();
        if r.read_until(b'\n', &mut buf)? == 0 {
            return Ok(());
        }
        // bufio.Scanner's limit: the line, with its '\n', must fit in MAX_LINE_LEN.
        if buf.len() > MAX_LINE_LEN {
            return Err(io::Error::new(io::ErrorKind::InvalidData, "line too long"));
        }

        let line = buf.trim_ascii();
        if line.is_empty() {
            continue;
        }

        let Ok(e) = serde_json::from_slice::<Entry>(line) else {
            rep.malformed += 1;
            continue;
        };
        let Some((status, dur_ms)) = e.checked() else {
            rep.malformed += 1;
            continue;
        };

        match rep.services.get_mut(e.service.as_ref()) {
            Some(s) => s.add(status, dur_ms),
            None => {
                let mut s = Stat::new();
                s.add(status, dur_ms);
                rep.services.insert(e.service.into_owned(), s);
            }
        }
    }
}

impl Report {
    fn print(&self, w: &mut impl Write) -> io::Result<()> {
        let mut names: Vec<&String> = self.services.keys().collect();
        names.sort_by(|a, b| {
            let (sa, sb) = (&self.services[*a], &self.services[*b]);
            (sa.errs * sb.requests)
                .cmp(&(sb.errs * sa.requests))
                .reverse()
                .then_with(|| a.cmp(b))
        });

        let header = [
            "service", "requests", "errors", "err_pct", "p50_ms", "p99_ms",
        ];
        let mut rows = vec![header.map(String::from).to_vec()];
        for name in names {
            let s = &self.services[name];
            rows.push(vec![
                name.clone(),
                s.requests.to_string(),
                s.errs.to_string(),
                format!("{:.2}", s.err_pct()),
                s.percentile(50).to_string(),
                s.percentile(99).to_string(),
            ]);
        }
        rows.push(vec!["malformed".to_string(), self.malformed.to_string()]);

        write_table(w, &rows)
    }
}

/// Writes rows like Go's tabwriter.NewWriter(w, 0, 0, 2, ' ', 0): each cell
/// but the last in its row is padded to its column's width plus 2. tabwriter
/// sizes a column over each run of rows that have it; here only the last row
/// is short, so sizing over all rows gives the same output.
fn write_table(w: &mut impl Write, rows: &[Vec<String>]) -> io::Result<()> {
    const PADDING: usize = 2;

    let mut widths: Vec<usize> = Vec::new();
    for row in rows {
        for (j, cell) in row[..row.len() - 1].iter().enumerate() {
            let n = cell.chars().count(); // tabwriter counts runes, so does {:<width$}
            match widths.get_mut(j) {
                Some(w) => *w = (*w).max(n),
                None => widths.push(n),
            }
        }
    }

    for row in rows {
        let (last, cells) = row.split_last().expect("rows are not empty");
        for (cell, width) in cells.iter().zip(&widths) {
            write!(w, "{cell:<0$}", width + PADDING)?;
        }
        writeln!(w, "{last}")?;
    }

    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    // Same input and expected output as TestRun in ../slo_report/main_test.go.
    #[test]
    fn run_reports_per_service() {
        // a: 4 requests, one 5xx -> 25%, p50 = 2nd fastest (20), p99 = 4th (40)
        // b: 404 is not an error -> 0%
        // c: one 503 -> 100%; sorted first
        // malformed: bad JSON, missing dur_ms, dur_ms over the max; the blank line is skipped
        const INPUT: &str = r#"{"service":"a","status":200,"dur_ms":10}
{"service":"a","status":500,"dur_ms":30}
{"service":"b","status":200,"dur_ms":5}
not json
{"service":"a","status":200,"dur_ms":20}

{"service":"c","status":200}
{"service":"b","status":404,"dur_ms":7}
{"service":"c","status":503,"dur_ms":100}
{"service":"c","status":200,"dur_ms":60001}
  {"service":"a","status":200,"dur_ms":40}
"#;
        const WANT: &str = "\
service    requests  errors  err_pct  p50_ms  p99_ms
c          1         1       100.00   100     100
a          4         1       25.00    20      40
b          2         0       0.00     5       7
malformed  3
";

        let file = tempfile::NamedTempFile::new().unwrap();
        std::fs::write(file.path(), INPUT).unwrap();
        let args = [file.path().to_str().unwrap().to_string()];

        // With all CPUs the ~500-byte file is cut into more ranges than it has
        // lines, so split_points must not lose or double-count a line.
        let all = thread::available_parallelism().unwrap().get();
        for workers in [1, all] {
            let (mut stdout, mut stderr) = (Vec::new(), Vec::new());
            let code = run(&args, workers, &mut stdout, &mut stderr);
            assert_eq!(
                code,
                0,
                "workers={workers}, stderr: {}",
                String::from_utf8_lossy(&stderr)
            );
            assert_eq!(
                String::from_utf8(stdout).unwrap(),
                WANT,
                "workers={workers}"
            );
        }
    }
}
