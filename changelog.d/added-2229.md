- A `dhcp:ra` setting in `warewulf.conf` (`warewulf`,
  `warewulf-no-default-route`, or `upstream`) selects whether and how the
  dnsmasq backend sends IPv6 Router Advertisements: as the default router
  (default; unset or unknown values behave as `warewulf`), with router
  lifetime 0, or not at all. `wwctl check` reports an unknown value. Only
  affects dnsmasq; with `upstream`, the upstream router must set the M or O
  flag or iPXE will not boot. #2229
