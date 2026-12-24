# Signals

A schedule can watch a `.jsonl` file, in this folder or anywhere else, and run when its rules hold.

## Append a line

One JSON object per line, with the `time` it happened. End every line with a newline.

    printf '{"time":"%s","level":"error","message":"disk full"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "{signals}/errors.jsonl"

## The time of a line

Put a `time` on every line. A rule that looks at the last few minutes, or at the silence of certain lines, is refused when those lines have none. The time may be in `time`, `ts`, `timestamp`, `at` or `date`. Write it as `2026-12-24T09:30:00Z`, with the zone, or as Unix seconds or milliseconds. A time more than 5 minutes ahead is ignored.

## Silence

A silence rule counts the seconds since the newest matching line. Use it for a heartbeat: a job appends a line each time it runs, and the rule holds when no line has arrived for too long. Keep the lines of a heartbeat file. Emptying it looks like silence.

## Show that all is well again

When a health check passes, empty its error file or delete it:

    : > "{signals}/errors.jsonl"

## Limits

Only the last 5 MB of a file is read. A line that is not one JSON object is skipped and counted. A field whose own name has a dot cannot be read, because a dot steps into a nested object.
