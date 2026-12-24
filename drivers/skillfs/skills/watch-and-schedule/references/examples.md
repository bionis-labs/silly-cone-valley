# Examples

Each JSON block is what you pass to `schedule_save`.

## A time alone

```json
{"name":"Weekly summary","days":["fri"],"time":"16:00","action":"tell","instructions":"Give the owner a summary of this week's work."}
```

## The file the examples read

```jsonl
{"time":"2026-12-24T09:00:00Z","level":"info","event":"order","total":40,"started":"2026-12-24T08:59:58Z","ended":"2026-12-24T09:00:00Z"}
{"time":"2026-12-24T09:40:00Z","level":"error","event":"order","total":90,"error":{"code":500},"message":"out of memory","started":"2026-12-24T09:39:52Z","ended":"2026-12-24T09:40:00Z"}
{"time":"2026-12-24T09:50:00Z","level":"error","event":"refund","total":35,"error":{"code":500},"message":"card declined","started":"2026-12-24T09:49:57Z","ended":"2026-12-24T09:50:00Z"}
{"time":"2026-12-24T09:55:00Z","level":"error","event":"payment","total":20,"error":{"code":502},"message":"gateway timeout 504","started":"2026-12-24T09:54:59Z","ended":"2026-12-24T09:55:00Z"}
```

A missing file has no lines and is not an error. Only the last 5 MB is read.

## One rule for each measure

A log that only grows needs `within` on every `count`, `sum`, `avg`, `min` and `max`, or old lines keep the rule true.

`count` is how many lines match. Here the log only grows, so three errors means three in the last hour.

```json
{"name":"Three errors","every":5,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"count","where":"level=error","within":60,"operator":">=","number":3}],"repeat":"no_open_goal","action":"goal","project":"Shop","instructions":"Fix the errors."}
```

`sum` adds up a number field.

```json
{"name":"Big day","every":60,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"sum","field":"total","within":1440,"operator":">","number":100}],"action":"tell","instructions":"Tell the owner the total."}
```

`avg` is the mean of a field. With `minus` it reads one field less another, and two timestamps give seconds.

```json
{"name":"Slow orders","every":15,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"avg","field":"ended","minus":"started","within":1440,"operator":">","number":3}],"action":"goal","project":"Shop","instructions":"Find why orders are slow and fix it."}
```

`min` is the smallest value.

```json
{"name":"Tiny order","every":60,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"min","field":"total","within":1440,"operator":"<","number":30}],"action":"tell","instructions":"Tell the owner about the smallest order."}
```

`max` is the largest value.

```json
{"name":"Huge order","every":60,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"max","field":"total","within":1440,"operator":">","number":80}],"action":"tell","instructions":"Tell the owner about the largest order."}
```

`silence` is the seconds since the newest matching line, for noticing a job that stopped. It takes no `within`. Do not empty a file that a silence rule watches.

```json
{"name":"No orders","every":10,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"silence","where":"event=order","operator":">","number":900}],"action":"tell","instructions":"No order for 15 minutes. Check the shop."}
```

## Picking lines with where

Words separated by spaces must all be true. A dot steps into an object.

- `level=error` equal, `level!=info` not equal. Case and type count: `level=Error` and `total="40"` match nothing here
- `error.code>=500`, `total<30` compare numbers or times
- `message~=timeout` contains, ignoring case
- `event^=pay` starts with, `event$=ment` ends with
- `message=~5\d\d` matches a regular expression
- `error` the field exists, `!error` it does not
- `level=error |= level=fatal` either one; use `( )` to group
- `message="out of memory"` quotes keep the spaces

`within` keeps only the lines of the last N minutes, by each line's time.

## Watching one problem until it is fixed

```json
{"name":"Errors, one fix at a time","every":15,"path":"/path/to/signals/shop.jsonl","rules":[{"measure":"count","where":"level=error","within":30,"operator":">=","number":1}],"repeat":"no_open_goal","action":"goal","project":"Shop","instructions":"Fix the newest error."}
```

## A health check

When nothing writes the file yet, write a small script and watch its file. The script appends a line when the check fails and empties the file when it passes, so the lines are the failures since it was last well, and the rule needs no `within`. Put your own command, with its arguments, after `if`.

```sh
#!/bin/sh
file=/path/to/signals/health.jsonl
if curl -fsS http://localhost:3000/health >/dev/null 2>&1; then
  : > "$file"
else
  printf '{"time":"%s","level":"error","message":"health check failed"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$file"
fi
```

Then watch it. Three failures in a row start the work.

```json
{"name":"Health check","every":5,"path":"/path/to/signals/health.jsonl","rules":[{"measure":"count","where":"level=error","operator":">=","number":3}],"repeat":"no_open_goal","action":"goal","project":"Shop","instructions":"The health check keeps failing. Find why and fix it."}
```

The script does not run by itself. Tell the owner that they must run it on a timer, such as cron or launchd.
