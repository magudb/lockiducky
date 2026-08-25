# Security

## What LockiDucky is not

LockiDucky is a convenience that makes you lock your screen more often than you
would on your own. It is **not** an authentication mechanism, and it should not
be the only thing standing between someone and your session.

Bluetooth presence is weak evidence. A paired device answers an L2CAP echo from
anywhere in range, including the other side of a wall or a bag on a desk you have
walked away from, and radio presence is spoofable by anyone willing to try. Treat
a locked screen as the security boundary and LockiDucky as the thing that
remembers to lock it.

The daemon holds `CAP_NET_RAW` so it can open a Bluetooth socket. It does not run
as root, does not need a setuid bit, and does not read or write anything outside
`~/.config/lockiducky`, `~/.local/state/lockiducky` and `$XDG_RUNTIME_DIR`.

`lock.command` and `lock.is_locked_command` run through `sh -c`. They come from
your own config file and are treated as trusted input, in the same way a shell
alias is.

## Reporting a vulnerability

Report privately through GitHub's
[security advisories](https://github.com/magudb/lockiducky/security/advisories/new)
rather than in a public issue.

Please include what an attacker gets out of it, since a lot of what looks like a
flaw here is the documented limit of presence detection rather than a bug. Expect
a reply within a couple of weeks; this is a spare-time project.

When attaching logs or a config, redact the Bluetooth address — it is a stable
identifier for hardware you carry.
