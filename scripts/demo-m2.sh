#!/bin/sh
set -eu

usage() {
  cat <<'EOF'
usage: scripts/demo-m2.sh [--real] [--hire] [--kinds] [--rooms] [--pace 12s] [--keep]

Builds the engine and a fake claude CLI into a temp folder, makes a scratch
repository with a bare scratch origin, starts the engine on its own state
folder and prints the address. Ctrl-C stops the engine and removes everything.

  --real       use your own claude login instead of the fake CLI. This spends
               Claude subscription usage on a real host, real builders and a
               real reviewer.
  --kinds      run the kinds demo (research, a document and code in one goal,
               then a goal of only research) instead of the floor demo. Same
               as SCV_DEMO_SCENARIO=kinds. With --real it only changes the
               goal sentence the script suggests.
  --rooms      run the war rooms demo: goals whose brief starts with a marker
               ([pingpong], [pingpong] [deadlock], [block], [conflict]) make
               the fake CLI's personas dispute, and an owner room you open by
               hand. Same as SCV_DEMO_SCENARIO=warroom. With --real the triggers
               cannot be forced, so only the owner room is shown: open it by
               hand from a persona's page.
  --hire       start with the product's own default team, only you and the host
               (SCV_TEAM=host), and hire a builder and a reviewer from the Floor
               yourself, from the Inbox card or, with --real, from the plan card. Without it
               the demo seeds the whole cast (SCV_TEAM=full) so a goal runs at
               once. It works with --kinds and --rooms: hire the people those
               demos name first.
  --pace DUR   how long each fake builder and reviewer takes to answer
               (default 12s, so the three first tasks overlap on screen).
               Ignored with --real.
  --keep       leave the temp folder in place on exit.
EOF
}

real=0
pace=12s
keep=0
team=full
scenario=${SCV_DEMO_SCENARIO:-floordemo}
while [ $# -gt 0 ]; do
  case "$1" in
    --real) real=1 ;;
    --kinds) scenario=kinds ;;
    --rooms) scenario=warroom ;;
    --hire) team=host ;;
    --pace) shift; pace="${1:?--pace needs a duration such as 12s}" ;;
    --keep) keep=1 ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
  shift
done

repo_root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$repo_root"

for tool in git go npm curl; do
  command -v "$tool" >/dev/null 2>&1 || { echo "demo-m2: $tool is needed and was not found" >&2; exit 1; }
done

if [ "$real" = 1 ]; then
  command -v claude >/dev/null 2>&1 || { echo "demo-m2: --real needs the claude CLI on your PATH, logged in" >&2; exit 1; }
  cat <<'EOF'
WARNING: --real runs the real claude CLI with your login. One goal makes about
a dozen runs (a host, builders, a reviewer for every task) and spends Claude
subscription usage. Press Ctrl-C within 8 seconds to stop.
EOF
  sleep 8
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/scv-demo-m2.XXXXXX")
work=$(cd "$work" && pwd -P)
engine_pid=""

cli_folders() {
  prefix=$(printf '%s' "$work/root" | sed 's/[^A-Za-z0-9]/-/g')
  case "$prefix" in *scv-demo-m2*) ;; *) return 0 ;; esac
  for dir in "$HOME/.claude/projects" "$HOME/Library/Caches/claude-cli-nodejs"; do
    for folder in "$dir/$prefix"*; do
      [ -e "$folder" ] && printf '%s\n' "$folder"
    done
  done
}

cleanup() {
  trap - INT TERM HUP EXIT
  if [ -n "$engine_pid" ] && kill -0 "$engine_pid" 2>/dev/null; then
    echo
    echo "demo-m2: stopping the engine"
    kill -INT "$engine_pid" 2>/dev/null || true
    waited=0
    while kill -0 "$engine_pid" 2>/dev/null && [ "$waited" -lt 40 ]; do
      sleep 1
      waited=$((waited + 1))
    done
    kill -KILL "$engine_pid" 2>/dev/null || true
  fi
  if [ "$real" = 1 ]; then
    leftovers=$(cli_folders)
    if [ -n "$leftovers" ] && [ "$keep" = 1 ]; then
      echo "demo-m2: the claude CLI left these transcript folders, delete them when you are done:"
      printf '  %s\n' $leftovers
    elif [ -n "$leftovers" ]; then
      printf '%s\n' "$leftovers" | while IFS= read -r folder; do rm -rf "$folder"; done
      echo "demo-m2: removed the claude CLI transcript folders this run created"
    fi
  fi
  if [ "$keep" = 1 ]; then
    echo "demo-m2: left $work in place"
  else
    rm -rf "$work"
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

echo "demo-m2: building the interface, the engine and the fake CLI"
[ -d frontend/node_modules ] || npm --prefix frontend ci --silent
SCV_FRONTEND_OUT="$work/dist" npm --prefix frontend run build --silent
mkdir -p "$work/bin" "$work/home"
{
  printf '{"Replace":{'
  sep=""
  (cd "$work/dist" && find . -type f | sed 's|^\./||') | while IFS= read -r file; do
    printf '%s"%s/frontend/dist/%s":"%s/dist/%s"' "$sep" "$repo_root" "$file" "$work" "$file"
    sep=","
  done
  printf '}}'
} > "$work/overlay.json"
go build -overlay "$work/overlay.json" -o "$work/bin/scvd" ./cmd/scvd
go build -o "$work/bin/fakeclaude" ./cmd/fakeclaude

export GIT_CONFIG_GLOBAL=/dev/null
export GIT_CONFIG_SYSTEM=/dev/null
repo="$work/demo"
origin="$work/origin.git"
mkdir -p "$repo"
git init -q --bare "$origin"
git -C "$repo" init -q --initial-branch=main
git -C "$repo" config user.name "Demo Owner"
git -C "$repo" config user.email "owner@example.com"
cat > "$repo/go.mod" <<'EOF'
module example.com/demo

go 1.24
EOF
cat > "$repo/demo.go" <<'EOF'
package demo

func Greet(name string) string {
	return "hello, " + name
}
EOF
cat > "$repo/demo_test.go" <<'EOF'
package demo

import "testing"

func TestGreet(t *testing.T) {
	if got := Greet("valley"); got != "hello, valley" {
		t.Fatalf("Greet(valley) = %q", got)
	}
}
EOF
printf '# Demo\n\nA tiny Go package with one function, Greet.\n' > "$repo/README.md"
git -C "$repo" add .
git -C "$repo" commit -q -m "the demo repository"
git -C "$repo" remote add origin https://github.com/acme/demo.git
git -C "$repo" config "url.$origin.pushInsteadOf" https://github.com/acme/demo.git

cat > "$work/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2" in
"pr list") exit 0 ;;
"pr create")
  cat > "$work/pr-body.md"
  echo "demo gh: no pull request was opened; the body it would have had is in $work/pr-body.md" >&2
  exit 1 ;;
esac
exit 1
EOF
chmod +x "$work/bin/gh"

if [ "$real" = 1 ]; then
  claude_bin=claude
  engine_home=$HOME
else
  claude_bin="$work/bin/claude"
  engine_home="$work/home"
  cat > "$claude_bin" <<EOF
#!/bin/sh
SCV_FAKE_CLAUDE=$scenario SCV_FAKE_PACE=$pace exec "$work/bin/fakeclaude" "\$@"
EOF
  chmod +x "$claude_bin"
fi

HOME=$engine_home PATH="$work/bin:$PATH" SCV_ROOT="$work/root" SCV_CLAUDE_BIN="$claude_bin" SCV_STANDUP_AT=off SCV_TEAM=$team SCV_PORT=0 \
  "$work/bin/scvd" serve 2> "$work/engine.log" &
engine_pid=$!

address=""
waited=0
while [ -z "$address" ] && [ "$waited" -lt 60 ]; do
  kill -0 "$engine_pid" 2>/dev/null || { echo "demo-m2: the engine stopped at start:" >&2; cat "$work/engine.log" >&2; exit 1; }
  address=$(SCV_ROOT="$work/root" "$work/bin/scvd" open 2>/dev/null || true)
  [ -n "$address" ] || { sleep 1; waited=$((waited + 1)); }
done
[ -n "$address" ] || { echo "demo-m2: the engine did not come up in 60 seconds, see $work/engine.log" >&2; exit 1; }

base=${address%%/#*}
token=${address##*#t=}
project_added=no
if curl -fsS -c "$work/cookies" -H 'Content-Type: application/json' -d "{\"token\":\"$token\"}" "$base/auth/session" >/dev/null 2>&1 &&
  curl -fsS -b "$work/cookies" -H "Origin: $base" -H 'X-SCV-Client: 1' -H 'Idempotency-Key: demo-m2-project' -H 'Content-Type: application/json' \
    -d "{\"type\":\"project.add\",\"payload\":{\"name\":\"Demo\",\"repository\":\"$repo\",\"base_branch\":\"main\"}}" "$base/api/v1/commands" >/dev/null 2>&1; then
  project_added=yes
fi

mode="the fake CLI (each builder and reviewer takes $pace)"
[ "$real" = 1 ] && mode="your real claude login"
cat <<EOF

Silly-Cone Valley, milestone M2 demo, running on $mode.

  Open this address in a browser:
    $address

  Scratch repository:  $repo   (branch main)
  Scratch remote:      $origin
  Engine log:          $work/engine.log
EOF
if [ "$project_added" = yes ]; then
  echo "  The project Demo is already added."
else
  echo "  Add the project yourself: Projects, name Demo, folder $repo, branch main."
fi
goal_text="add a /version endpoint with a test and a README line"
fake_plan="The fake host ignores the text and plans its fixed five tasks."
if [ "$scenario" = kinds ]; then
  goal_text="Pick a rate-limiting algorithm for the public API, write it down as a contract, and implement it."
  fake_plan='The fake host plans research, a document and code for any sentence, except one that names "Compare three Go rate-limiting libraries": that gets one research task. Use it as a second goal.'
fi
if [ "$scenario" = warroom ] && [ "$real" = 0 ]; then
  goal_text="[pingpong] Add the alpha module"
  fake_plan='The fake host plans one task for any sentence, or two for one that starts with [block] or [conflict], and copies the markers into the task titles. [pingpong]: the reviewer asks for changes twice, a war room opens and decides. [pingpong] [deadlock]: the second party objects and the room comes to you. [block] or [conflict]: the builders of two tasks dispute.'
fi
if [ "$team" = host ]; then
  cat <<EOF

  The team starts with only you and the host. Before the goal, open the Floor:
  the Hire people tray lists the cast. Press Hire Dinesh and Hire Gilfoyle (a
  builder and a reviewer) to hire them yourself. Or skip that: approve the plan
  anyway, and each ready task waits with "no builder on the floor yet" while the
  Inbox shows a card that says who to hire, one button on the card. The fake host
  never asks for people on the plan card; a real host does ("Approve and hire").
  Send home on a person's Team card undoes a hire.
EOF
fi
cat <<EOF

  Then: Goals, New goal, project Demo, and type
    $goal_text
  Press Submit goal, read the plan card, press Approve plan, watch the tasks,
  and when the goal is ready press Approve push.
EOF
if [ "$real" = 0 ]; then
  echo "  $fake_plan"
fi
cat <<EOF
  After the push, the pull request body is saved to $work/pr-body.md.

  The conversations: Team, then Open conversation under a name. Talk to Erlich
  before and during the goal, and open Dinesh and Gilfoyle to see their task
  cards.

Press Ctrl-C to stop the engine and remove everything.
EOF
if [ "$scenario" = warroom ]; then
  if [ "$real" = 1 ]; then
    echo "  War rooms with --real: the triggers cannot be forced, so only the owner room is shown."
    echo "  Open Team, a persona that is not Erlich, Open a war room, pick the other persona, type a topic."
  else
    echo "  War rooms by hand: open Team, Dinesh, Open a war room, pick Gilfoyle and type a topic."
    echo "  Put [deadlock], [long] or [silent] in the topic to see the room come to you, a refused"
    echo "  long statement, or a turn that does not speak."
  fi
fi

wait "$engine_pid" || true
