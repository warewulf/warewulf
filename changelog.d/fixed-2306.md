- IPv4 PXE can serve x86_64 and aarch64 shim and GRUB binaries installed on
  the same server. aarch64 clients load `warewulf/aarch64/shim.efi` with
  `grubaa64.efi` and `grub.efi` alongside it. #2306
