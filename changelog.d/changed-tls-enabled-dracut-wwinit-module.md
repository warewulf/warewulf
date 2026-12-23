- When TLS is enabled, the dracut `wwinit` module no longer falls back to plain
  HTTP for the runtime overlay if the system overlay has no server certificate.
  It skips the runtime overlay with a warning, as `wwclient` does.
  GHSA-jv3w-32mw-2mcp
