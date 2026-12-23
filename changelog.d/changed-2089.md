- Node boot now stops when a `wwinit.d` script fails, such as when Ignition,
  `sfdisk`, or `mkfs` fails to set up a disk. In a two-stage boot, dracut
  halts or drops to its emergency shell; in a single-stage boot, the node
  reboots after one minute and retries. Previously the failure was ignored and
  boot continued. #2089 #2337
