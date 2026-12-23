- `warewulfd` no longer requires an asset key for any `/efiboot/` file
  (`shim.efi`, GRUB, `grub.cfg` and iPXE binaries). Firmware cannot send one,
  and these files sit unprotected on a node's EFI partition. #2348
