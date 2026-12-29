# Security

## Reporting a problem

Please use **Report a vulnerability** on the Security tab of this repository, which only the maintainers can read. If the button is not there, open an issue that says you have something to report, without the details.

Only the latest release is looked after. This is a hobby project, so there is no promised response time and no reward.

## What GIOS is meant to guarantee

- **It serves this computer only.** The local server listens on 127.0.0.1 and refuses requests that come from other websites or carry another host name.
- **It reaches only known hosts.** Every request passes `internal/egress`, which holds the list of allowed hosts, their pace and their daily limits. Anything else is refused, and so are redirects to other hosts.
- **Radio is the one exception,** since a station can be anywhere. The program relays the sound over https only, refuses addresses inside the home network, and serves pieces of a stream only when it has signed their address itself.
- **The window runs only its own code.** Its content security policy allows no scripts, pictures or connections from elsewhere. Text from feeds is shown as text, never as markup.
- **It says nothing about you.** No account, no telemetry, no identifying header. Services see an internet address and what is asked for, as any website does.
- **A key stays with you.** Optional keys are kept as plain text in `gios.cfg` in the `data` folder and sent only to the service they belong to. The window never shows them again, and the program never writes them to its log. Leave the `data` folder out when you share a copy.
- **The optional AI writer** is fetched by `scripts/get-model.ps1` from fixed addresses and checked against known SHA-256 sums. It listens on 127.0.0.1 only, and every sentence it writes is checked against the facts before it is shown.

If you find a way around any of these, that is a security problem worth reporting.

## What it does not guarantee

`GIOS.exe` is not signed, so Windows warns about it. Releases are built by GitHub from the source code of their tag and come with a checksum. If you prefer, build it yourself with `scripts\build.ps1`.

The data itself can be wrong. GIOS is not an emergency service.
