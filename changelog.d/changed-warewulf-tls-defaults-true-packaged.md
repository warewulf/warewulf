- `warewulf:tls` defaults to `true`, and the packaged `warewulf.conf` sets it.
  `warewulfd` creates a key and self-signed certificate in `/etc/warewulf/tls/`
  at startup if none exist; if only one of the two exists, `warewulfd` and
  `wwctl configure tls` report the missing file and stop, rather than replace
  the other. `warewulfd`, `wwctl configure`, and `wwctl check` warn when TLS is
  disabled. After upgrading, rebuild overlays and reboot nodes so that they
  receive the certificate; until then they cannot fetch runtime overlay
  updates. Set `tls: false` to keep plain HTTP. GHSA-jv3w-32mw-2mcp
