> Laurie wrote this from pages on the open web. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it.

## Question

> Which rate-limiting algorithm should the public API use?

## Summary

> Token bucket and sliding window both fit; the token bucket is simpler.

## Claims

- c1 (observed: s1): Library A implements a token bucket.
- c2 (single-source: s2): Library B is about twice as fast as A.
- c3 (inferred from c1): A is enough for 100 requests a minute per key.

## Sources

- s1 (opened): https://example.org/a/docs/limits Library A: limits
- s2 (not opened): https://blog.example.net/benchmarks A blog benchmark
