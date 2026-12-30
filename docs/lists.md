# Lists of countries

A user can send a country past the tunnel, or alone into it. For that dxtun has
to know which addresses and which names are that country's. The package `lists`
reads them from a small text file that is signed.

You don't need this format. `split.Split` takes any set of addresses and names,
so you can fill it from wherever you like.

## The format

Plain text. Every line ends with a line feed. The first word says what a line
is, one space follows, the rest is the value.

```
country 1 ir
note names from domain-list-community, MIT License, …
ip 2.57.3.0 256
ip 2.144.0.0 262144
name www.example.com
under ir
word example
pattern ^shop[0-9]+\.example\.com$
signature kcxHhrBf…
```

| Line | Meaning |
|---|---|
| `country 1 ir` | Always first: the version of the format and the country in two small letters. |
| `note …` | For people, such as whose names these are. |
| `ip 2.57.3.0 256` | 256 IPv4 addresses from this one on. |
| `name www.example.com` | This name alone. |
| `under example.com` | This name and all below it. |
| `word example` | Every name that has this in it. |
| `pattern …` | Every name that fits this regular expression (RE2). |
| `signature …` | Always last: base64 of an RSA signature (PKCS#1 v1.5, SHA-256) over everything before this line. |

- Names are in small letters and in the form the DNS has them (`xn--…`).
- There is no IPv6: apps get none through the tunnel.
- A reader leaves out a kind of line it does not know, so a new kind needs no
  new version. The version goes up only when a list would be read wrong
  without.
- A reader refuses a list that is not signed by one of the keys it was given, not
  of the country it asked for, or has a line it knows and cannot read.
- A list has no date in it. Built again from the same sources it is the same
  file, so nothing has to be published when nothing changed.

## Where the data can come from

Defyx VPN builds its lists every week from two public sources:

| What | Source | Terms |
|---|---|---|
| Addresses | `nro-delegated-stats`, the registries' daily file of who holds which block | free to use, no warranty |
| Names | [`domain-list-community`](https://github.com/v2fly/domain-list-community) | MIT; its notice goes into every list with names |

The registries know where a block is registered, not where it is used.
