- `warewulfd` now serves the configured iPXE EFI binaries (the relative-path
  values of `tftp.ipxe` in `warewulf.conf`) over HTTP at `/efiboot/<path>`,
  where `<path>` is the `tftp.ipxe` value, from the iPXE source directory.
  These files are served without node identification, and anonymous
  downloads are not recorded in `wwctl node status`; a DHCP rule
  that hands UEFI HTTP boot clients this URL starts iPXE instead of shim and
  GRUB. #2348
