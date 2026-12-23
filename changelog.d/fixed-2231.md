- The dnsmasq and dhcpd host overlays now hand the UEFI HTTP boot URI to
  clients of every architecture, including aarch64, and dhcpd does so whether
  or not `grubboot` is enabled. #2231
