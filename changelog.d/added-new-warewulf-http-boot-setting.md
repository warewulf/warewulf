- New `warewulf:http boot` setting in warewulf.conf (`grub`, the default, or
  `ipxe`) chooses what UEFI HTTP boot clients start: the shim/GRUB chain or the
  `/efiboot/` iPXE URL added above. The dnsmasq and dhcpd templates hand UEFI
  HTTP boot clients the configured target per architecture, and `wwctl upgrade
  config` carries the key over from legacy configurations.
