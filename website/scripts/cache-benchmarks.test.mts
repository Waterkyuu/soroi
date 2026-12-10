import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import {
	parseCacheBenchmarks,
	homepageCacheBenchmarks,
	millionOpsPerSecond,
	benchmarkSource,
} from "./cache-benchmarks.mts";

const report = await readFile(new URL(`../../${benchmarkSource.path}`, import.meta.url), "utf8");

test("homepage measurements retain the exact preview 3 report and all 48 cases", () => {
	assert.equal(createHash("sha256").update(report).digest("hex"), benchmarkSource.sha256);
	const rows = parseCacheBenchmarks(report);
	assert.equal(rows.length, 48);
	assert.equal(new Set(rows.map((row) => row.name)).size, 48);
	const get = rows.find(
		(row) =>
			row.operation === "Get" && row.policy === "Default" && row.keys === 1024 && row.workers === 8,
	);
	assert.ok(get);
	assert.equal(get.ns, 5.3945);
	assert.equal(get.minimum, 5.121);
	assert.equal(get.maximum, 5.626);
	assert.equal(get.bytes, 0);
	assert.equal(get.allocations, 0);
	assert.equal(millionOpsPerSecond(get.ns).toFixed(1), "185.4");
});

test("throughput converts aggregate nanoseconds to millions of operations per second", () => {
	assert.equal(millionOpsPerSecond(10), 100);
	assert.equal(millionOpsPerSecond(100), 10);
	assert.throws(() => millionOpsPerSecond(0));
	assert.throws(() => millionOpsPerSecond(Number.NaN));
});

test("incomplete, duplicated, and malformed benchmark reports fail instead of publishing numbers", () => {
	const first = report.split("\n").find((line) => line.startsWith("| BenchmarkCacheBaseline/"));
	assert.ok(first);
	const missingAllocation = first.split("|");
	missingAllocation[6] = "";
	for (const invalid of [
		report.replace(first, ""),
		report + "\n" + first,
		report.replace(first, missingAllocation.join("|")),
		report.replace(first, first.replace("21.27", "invalid")),
	]) {
		assert.throws(() => parseCacheBenchmarks(invalid));
	}
});

test("the homepage keeps six comparable rows across both key populations", () => {
	const rows = homepageCacheBenchmarks(parseCacheBenchmarks(report));
	assert.equal(rows.length, 6);
	assert.deepEqual(
		rows.map((row) => [row.operation, row.keys]),
		[
			["Get", 1],
			["Get", 1024],
			["Set", 1],
			["Set", 1024],
			["Mixed", 1],
			["Mixed", 1024],
		],
	);
	assert.ok(rows.every((row) => row.workers === 8 && row.policy === "Default"));
});
