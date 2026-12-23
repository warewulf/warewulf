- **Breaking:** The `host` overlay has been removed and host overlays are no
  longer applied implicitly. Each service's host overlays must be listed in its
  `overlays` key in `warewulf.conf` (`dhcp`, `tftp`, `nfs`, `ssh`, and
  `hostfile`); `wwctl configure` does not apply host overlays for a service
  with no `overlays` listed. Run `wwctl upgrade config` after upgrading to add
  them to an existing `warewulf.conf`.
