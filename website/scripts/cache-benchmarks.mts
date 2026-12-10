// Pin the recorded matrix whose library sources match the third v0.4.0 preview.
export const benchmarkSource = {
	version: "v0.4.0-alpha.0.3",
	commit: "b5c96bca83fb04477ed88bc868b66b8ddd575483",
	path: "benchmarks/cache_matrix/results/2026-12-09-reusable-value-slot/report.md",
	sha256: "b9d190303505c9f546431c17154370b0bfa03defdfc4514855c44d521f1d7696",
};

// CacheMeasurement retains the workload dimensions and candidate measurements.
export interface CacheMeasurement {
	name: string;
	operation: string;
	policy: string;
	keys: number;
	workers: number;
	ns: number;
	minimum: number;
	maximum: number;
	bytes: number;
	allocations: number;
}

// millionOpsPerSecond converts parallel aggregate ns/op into millions of ops/s.
export function millionOpsPerSecond(ns: number): number {
	if (!Number.isFinite(ns) || ns <= 0) throw new Error("Invalid benchmark duration");
	return 1000 / ns;
}

// parseCacheBenchmarks rejects incomplete evidence instead of publishing partial results.
export function parseCacheBenchmarks(report: string): CacheMeasurement[] {
	const names = new Set<string>();
	const rows = report.split("\n").filter((line) => line.startsWith("| BenchmarkCacheBaseline/"));
	if (rows.length !== 48) throw new Error("Expected the complete 48-case cache matrix");
	return rows.map((line) => {
		const cells = line
			.split("|")
			.slice(1, -1)
			.map((cell) => cell.trim());
		const name = cells[0];
		const workload = name.match(
			/^BenchmarkCacheBaseline\/(Get|Set|Mixed)\/Keys=(1|1024)\/(Default|GCTime|MaxAge|MaxEntries)(-8)?$/,
		);
		const measurement = cells[2]?.match(/^([\d.]+) \(([\d.]+)–([\d.]+)\)$/);
		if (
			cells.length !== 8 ||
			!workload ||
			!measurement ||
			names.has(name) ||
			!/^\d+$/.test(cells[5]) ||
			!/^\d+$/.test(cells[7])
		) {
			throw new Error(`Invalid cache benchmark case: ${name}`);
		}
		names.add(name);
		const [ns, minimum, maximum] = measurement.slice(1).map(Number);
		const bytes = Number(cells[5]);
		const allocations = Number(cells[7]);
		if (
			![ns, minimum, maximum].every((value) => Number.isFinite(value) && value > 0) ||
			minimum > ns ||
			maximum < ns ||
			![bytes, allocations].every((value) => Number.isInteger(value) && value >= 0)
		) {
			throw new Error(`Invalid cache benchmark measurement: ${name}`);
		}
		return {
			name,
			operation: workload[1],
			keys: Number(workload[2]),
			policy: workload[3],
			workers: workload[4] ? 8 : 1,
			ns,
			minimum,
			maximum,
			bytes,
			allocations,
		};
	});
}

// homepageCacheBenchmarks selects six default-policy rows under the same concurrency.
export function homepageCacheBenchmarks(rows: CacheMeasurement[]): CacheMeasurement[] {
	return ["Get", "Set", "Mixed"].flatMap((operation) =>
		rows.filter(
			(row) => row.operation === operation && row.policy === "Default" && row.workers === 8,
		),
	);
}
