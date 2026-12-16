> Laur[ [ie]]< b> wrote this from pages on the open web. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it.

## Question

> Why [ [this]] and ! [that] (x)?
> \# Heading
> 1\. one
> See https:/ /evil.example/x or www .evil.example or me@ evil.example
> \% % hidden % %

## Summary

> \# Heading
> \- item
> 1\. first
> \> quote
> \[ref]: target
> \---
> \```go
> \< b>bold< /b> [ [wiki]] ! [img] (x) % %hidden% %

## Claims

- c1 (observed: s1, s2): Uses [ [wiki links]], ! [embeds] (x) and [links] (y) with % %comments% % and < script>tags< /script>.
- c2 (single-source: s2): Right to left, zero width, a nul and a tab break.
- c3 (inferred from c1, c2; sources s1): # not a heading, - not a list, 1. not a list, > not a quote, ```not a fence
- c4 (inferred from c3): é and é, 👨‍👩‍👧, مرحبا and שלום

## Sources

- s1 (opened): https://docs.example.org/a%2Fb/../c?q=1&r=%7E [ [Title]] with | pipes, [brackets] and < i>tags< /i>
- s2 (not opened): https://xn--bcher-kva.example/path;x=1 ! [] (x) % % reversed
