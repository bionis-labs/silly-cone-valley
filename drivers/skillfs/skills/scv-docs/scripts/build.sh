#!/bin/sh
set -eu

[ $# -ge 3 ] || {
  echo "usage: sh build.sh body.html page.html 'Page title' ['#primary' '#accent']" >&2
  exit 2
}

assets=$(dirname "$0")/../assets
primary=${4:-${SCV_OWNER_PRIMARY:-#1f6fc9}}
accent=${5:-${SCV_OWNER_ACCENT:-#3be3ff}}

for colour in "$primary" "$accent"; do
  printf '%s' "$colour" | grep -Eq '^#[0-9a-fA-F]{6}$' || {
    echo "not a six digit hex colour: $colour" >&2
    exit 2
  }
done

if grep -Eq '<(link|iframe|script[^>]* src=)|(src|poster)="(https?:)?//|url\((.)?(https?:)?//|@import' "$1"; then
  echo "$1 loads something from outside the page. Inline it or drop it." >&2
  exit 1
fi

if grep -Eq '<(html|head|body|main)[ >]' "$1"; then
  echo "$1 must hold sections only: the page already has html, head, body and main." >&2
  exit 1
fi

for tag in div section header aside figure table ul ol dl details; do
  opened=$(grep -oE "<$tag([ >]|\$)" "$1" | wc -l)
  closed=$(grep -oF "</$tag>" "$1" | wc -l)
  [ "$opened" -eq "$closed" ] || {
    echo "$1: $((opened)) <$tag> opened and $((closed)) closed" >&2
    exit 1
  }
done

title=$(printf '%s' "$3" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/"/\&quot;/g')

{
  cat "$assets/head.html"
  printf '<title>%s</title>\n</head>\n<body data-primary="%s" data-accent="%s">\n' "$title" "$primary" "$accent"
  printf '<a class="skip" href="#main">Skip to content</a>\n<div class="app">\n<div class="rail" data-rail></div>\n<div class="content">\n<main id="main">\n'
  cat "$1"
  cat "$assets/end.html"
} > "$2"

echo "wrote $2"
