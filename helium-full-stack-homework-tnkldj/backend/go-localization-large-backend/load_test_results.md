# A/B Allocation Load Test Results

**Date:** 2026-02-17 21:37:01

## Test Configuration

| Parameter | Value |
|-----------|-------|
| Total Users | 1000 |
| Repeats per User | 5 |
| Total Requests | 5000 |

## Consistency Verification

**Result: PASS**

| Metric | Count |
|--------|-------|
| Consistent | 1000/1000 (100.0%) |
| Inconsistent | 0 |
| Errors | 0 |

Each user was assigned to exactly one payload across all repeated requests, confirming deterministic allocation.

## Payload Distribution

| Payload | Users | Percentage |
|---------|-------|------------|
| localization_dummy_3.json | 172 | 17.2% |
| localization_dummy_4.json | 167 | 16.7% |
| localization_example.json | 160 | 16.0% |
| localization_example_2.json | 166 | 16.6% |
| nested_large.json | 167 | 16.7% |
| small_payload.json | 168 | 16.8% |

Expected even split: ~16.7% per payload (167 users each)

## Latency Statistics

| Metric | Value |
|--------|-------|
| Minimum | 0 ms |
| Average | 137 ms |
| p50 (median) | 122 ms |
| p90 | 277 ms |
| p99 | 443 ms |
| Maximum | 639 ms |

## Methodology

1. Generated random UUIDs to simulate distinct users
2. Sent multiple requests per user to verify deterministic assignment
3. Verified each user always received the same `selectedPayloadName` and `payload`
4. Checked distribution across payloads for approximate evenness
5. The server uses FNV-1a hash of the userId modulo the number of payloads for assignment
