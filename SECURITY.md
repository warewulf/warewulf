# Security Policy

## Supported versions

Security fixes are made for the latest minor release series, and are published
in a patch release. Earlier series do not receive security fixes; upgrade to the
latest release to get them.

## Reporting a vulnerability

Report vulnerabilities privately through GitHub:

**<https://github.com/warewulf/warewulf/security/advisories/new>**

Do not report vulnerabilities in public issues, pull requests, or on Slack.

If you cannot use GitHub, email the members of the Technical Steering
Committee (TSC) listed in [MAINTAINING.md](MAINTAINING.md).

Please include:

- the affected version or commit;
- the relevant configuration (`warewulf.conf`, node and profile settings);
- steps to reproduce the problem; and
- the impact you expect it to have.

A CWE or CVSS score is welcome but not required.

Before reporting, you may want to read Warewulf's documented trust model in
the [Security](https://warewulf.org/docs/main/server/security.html) and
[REST API](https://warewulf.org/docs/main/server/api.html) sections of the
user guide. For example, access to the REST API is documented as equivalent to
`root` access on the Warewulf server.

## What to expect

- We acknowledge your report within **7 days**.
- We send an initial assessment within **14 days**.
- We aim to release a fix and disclose the vulnerability within **90 days** of
  the report. That date can be moved by agreement, if a fix needs more time or
  if the vulnerability is already being exploited. Please do not disclose the
  vulnerability publicly before then.
- We credit you in the advisory, under the name you choose, unless you would
  rather not be credited.

## Advisories

For vulnerabilities in Warewulf's own code, the project publishes a
[GitHub security advisory](https://github.com/warewulf/warewulf/security/advisories)
and requests a CVE ID through GitHub. This includes vulnerabilities whose fix
has already been released. Vulnerabilities in third-party dependencies are
normally addressed by updating the dependency and noting the change in the
[CHANGELOG](CHANGELOG.md).

The TSC handles security reports according to the process in
[MAINTAINING.md](MAINTAINING.md#security).
