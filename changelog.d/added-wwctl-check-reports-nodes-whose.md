- `wwctl check` reports nodes whose `wwclient` binary has a different CPU
  architecture than the kernel they boot, naming the fix (assign the
  `wwclient.<arch>` overlay instead of `wwclient`).
