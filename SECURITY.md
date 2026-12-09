# Security policy

This repository is a personal fork of [gocraft/dbr](https://github.com/gocraft/dbr)
used as a learning project. It is not a supported product and makes no
production-readiness guarantee.

## Reporting a vulnerability

Please report suspected vulnerabilities privately through GitHub's
**Report a vulnerability** button on this repository's Security tab
(private vulnerability reporting). Do not open a public issue, pull request
or discussion with exploit details or credential values.

Include the affected version or commit, the database/driver involved, a
minimal reproduction, and whether you believe the issue also affects upstream.

## Issues inherited from upstream

Most code here comes from gocraft/dbr. When a confirmed vulnerability also
affects upstream, the fork maintainer will coordinate disclosure with the
upstream maintainers through their private channel (or, if none exists, a
minimal public issue without exploit details) before publishing details here.

## Credentials

No credentials are stored in this repository or its CI configuration. CI uses
only disposable test databases with throwaway passwords defined in
[`test/compose.yaml`](test/compose.yaml); it needs no repository secrets.

The inherited CircleCI configuration contained a FOSSA API-key-shaped value.
That configuration has been removed from the fork, but the value remains in
upstream and in this repository's history. Its validity and owner were not
verified, and the fork maintainer cannot rotate it; rotation is the upstream
credential owner's responsibility. Do not use or test the value.
