# Signals

A schedule can watch a `.jsonl` file, in this folder or anywhere else, and run when its rules hold.

## Append a line

One JSON object per line:

    printf '{"time":"%s","level":"error","message":"disk full"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> errors.jsonl

## The time of a line

Put it in `time`, `ts`, `timestamp`, `at` or `date`, as RFC 3339 (`2026-12-24T09:30:00Z`) or as Unix seconds or milliseconds. Rules use it to keep the last few minutes and to measure silence.

## Show that all is well again

When a health check passes, empty its file or delete it:

    : > errors.jsonl

## Limits

Only the last 5 MB of a file is read. A line that is not a JSON object is skipped and counted.
