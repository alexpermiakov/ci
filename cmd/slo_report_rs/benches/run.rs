//! Counterpart of BenchmarkRun in ../slo_report/main_test.go: run() on a
//! generated 200k-line access log, with 1 worker and with one per CPU.
//!
//!     cargo bench                      # go test -bench Run -run '^$'
//!     cargo bench -- 'cores=1$'        # go test -bench 'Run/cores=1$' -run '^$'

use std::fs::{self, File};
use std::io::{self, BufWriter, Write};
use std::path::Path;
use std::thread;

use criterion::{
    BenchmarkId, Criterion, SamplingMode, Throughput, criterion_group, criterion_main,
};
use rand::rngs::StdRng;
use rand::{RngExt, SeedableRng};

fn bench_run(c: &mut Criterion) {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("access.jsonl");
    let size = write_log(&path, 200_000).unwrap();
    let args = [path.to_str().unwrap().to_string()];

    let mut group = c.benchmark_group("run");
    group.throughput(Throughput::BytesDecimal(size)); // MB/s, like b.SetBytes
    // One run takes tens of milliseconds: take 10 samples of equal size
    // instead of criterion's default 100 samples of growing size.
    group.sample_size(10).sampling_mode(SamplingMode::Flat);

    let all = thread::available_parallelism().unwrap().get();
    for cores in [1, all] {
        let id = BenchmarkId::from_parameter(format!("cores={cores}"));
        group.bench_with_input(id, &cores, |b, &cores| {
            b.iter(|| {
                let code = slo_report::run(&args, cores, &mut io::sink(), &mut io::sink());
                assert_eq!(code, 0, "run returned {code}");
            })
        });
    }
    group.finish();
}

// (service, pod, endpoints); an endpoint is "METHOD path", the path has one %d for an id
const SERVICES: &[(&str, &str, &[&str])] = &[
    (
        "checkout",
        "checkout-7d9f8b6c5",
        &[
            "GET /api/v1/cart/%d",
            "POST /api/v1/cart/%d/items",
            "POST /api/v1/checkout/%d/confirm",
        ],
    ),
    (
        "payments",
        "payments-5c8d7f9b4",
        &["POST /api/v1/payments/%d/charge", "GET /api/v1/payments/%d"],
    ),
    (
        "catalog",
        "catalog-6f4b9c7d8",
        &[
            "GET /api/v1/products/%d",
            "GET /api/v1/categories/%d/products?limit=50",
        ],
    ),
    (
        "search",
        "search-8b7c6d5f4",
        &["GET /api/v1/search?q=wireless+headphones&page=%d"],
    ),
    (
        "auth",
        "auth-9d8e7f6a5",
        &[
            "POST /api/v1/sessions/%d/refresh",
            "GET /api/v1/users/%d/profile",
        ],
    ),
];
const POD_SUFFIXES: &[&str] = &["x2k4p", "9qzlm", "b7tnc"];
const REGIONS: &[&str] = &["eu-west-1", "us-east-1"];
const USER_AGENTS: &[&str] = &[
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
    "okhttp/4.12.0",
    "Go-http-client/2.0",
];

/// Writes n lines shaped like writeLog's in ../slo_report/main_test.go: the
/// same fields, services, endpoints, status mix and latencies, but another
/// RNG, so the file is similar rather than byte-identical. Returns its size.
fn write_log(path: &Path, n: u64) -> io::Result<u64> {
    let mut rng = StdRng::seed_from_u64(1); // fixed seed: the same file every time
    let mut w = BufWriter::new(File::create(path)?);

    for i in 0..n {
        let (service, pod, endpoints) = SERVICES[rng.random_range(0..SERVICES.len())];
        let endpoint = endpoints[rng.random_range(0..endpoints.len())];
        let (method, path_fmt) = endpoint.split_once(' ').unwrap();

        // about 2% server errors, 6% client errors, the rest success
        let (status, level) = match rng.random_range(0..100) {
            0..2 => ([500, 502, 503, 504][rng.random_range(0..4)], "error"),
            2..8 => ([400, 401, 404, 429][rng.random_range(0..4)], "warn"),
            _ if method == "POST" => (201, "info"),
            _ => (200, "info"),
        };

        // mostly tens of milliseconds, with a rare slow request of 1-10 s
        let exp = -(1.0 - rng.random::<f64>()).ln(); // Exp(1), like Go's ExpFloat64
        let mut dur = (exp * 80.0) as u32;
        if rng.random_range(0..200) == 0 {
            dur += 1000 + rng.random_range(0..9000);
        }

        let bytes_in = if method == "POST" {
            100 + rng.random_range(0..4000)
        } else {
            0
        };

        // 2 ms apart from 2026-11-25T13:00:00.000Z (the hour isn't wrapped
        // past 23, which is ~20M lines in)
        let ms = i * 2;
        writeln!(
            w,
            concat!(
                r#"{{"ts":"2026-11-25T{:02}:{:02}:{:02}.{:03}Z","level":"{}","service":"{}","pod":"{}-{}","region":"{}","#,
                r#""method":"{}","path":"{}","status":{},"dur_ms":{},"bytes_in":{},"bytes_out":{},"#,
                r#""client_ip":"10.{}.{}.{}","user_agent":"{}","user_id":"u_{}","#,
                r#""trace_id":"{:016x}{:016x}","span_id":"{:016x}"}}"#,
            ),
            13 + ms / 3_600_000,
            ms / 60_000 % 60,
            ms / 1000 % 60,
            ms % 1000,
            level,
            service,
            pod,
            POD_SUFFIXES[rng.random_range(0..POD_SUFFIXES.len())],
            REGIONS[rng.random_range(0..REGIONS.len())],
            method,
            path_fmt.replacen("%d", &rng.random_range(0..1_000_000).to_string(), 1),
            status,
            dur,
            bytes_in,
            200 + rng.random_range(0..20_000),
            rng.random_range(0..256),
            rng.random_range(0..256),
            rng.random_range(0..256),
            USER_AGENTS[rng.random_range(0..USER_AGENTS.len())],
            rng.random_range(0..100_000),
            rng.random::<u64>(),
            rng.random::<u64>(),
            rng.random::<u64>(),
        )?;
    }

    w.flush()?;
    Ok(fs::metadata(path)?.len())
}

criterion_group!(benches, bench_run);
criterion_main!(benches);
