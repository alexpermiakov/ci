//! Command line for the slo_report library: `slo_report <file>`.
//!
//! The number of worker threads is the number of CPUs, or SLO_WORKERS if set
//! (the counterpart of GOMAXPROCS for the Go version).

use std::env;
use std::io;
use std::process::ExitCode;
use std::thread;

fn main() -> ExitCode {
    let args: Vec<String> = env::args().skip(1).collect();
    let workers = env::var("SLO_WORKERS")
        .ok()
        .and_then(|v| v.parse().ok())
        .filter(|&n| n > 0)
        .unwrap_or_else(|| thread::available_parallelism().map_or(1, |n| n.get()));

    ExitCode::from(slo_report::run(
        &args,
        workers,
        &mut io::stdout().lock(),
        &mut io::stderr(),
    ))
}
