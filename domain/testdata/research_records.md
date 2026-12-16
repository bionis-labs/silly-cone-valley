> Laurie wrote this from memory and from earlier research records, and no web page was opened. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it.

## Question

> Which rate-limiting algorithm should the public API use?

## Summary

> The earlier research settles it.

## Claims

- c1 (observed: s1): The token bucket is the simpler fit.
- c2 (single-source: s2): Library B is a sliding window.
- c3 (inferred from c1, c2): So the bucket is enough.

## Sources

- s1 (opened): record:research/2026-11-28-rate-limits The rate limit survey
- s2 (not opened): https://blog.example.net/benchmarks A blog benchmark
