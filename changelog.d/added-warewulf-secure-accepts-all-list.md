- `warewulf:secure` accepts `all` or a list of routes (`runtime`, `system`,
  `files`) that require a privileged source port. `true` still secures
  `runtime` and `files`. `all` includes routes added in later releases.
  Securing `system` requires the two-stage dracut boot; iPXE and GRUB cannot
  fetch the system overlay from a privileged port. Node images also need this
  release's `warewulf-dracut` package and a rebuilt initramfs; an earlier
  wwinit module fetches the system overlay from an unprivileged port and fails
  to boot. `wwctl check` reports nodes that do not boot two-stage, but cannot
  detect an outdated initramfs.
