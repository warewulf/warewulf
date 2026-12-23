- (preview) TPM attestation of nodes. With `--tpm=true` on a node or profile,
  the runtime overlay is released only to the enrolled machine, after it proves
  with its TPM that it booted the kernel and images the server sent. Requires
  TLS and GRUB boot. See the TPM section of the user guide. #2136
  - `wwctl node tpm` (`list`, `verify`, `approve`, `reset`) manages
    TPM enrollment and attestation.
  - `wwclient` attests automatically when the server requests it, and
    `wwclient --attest` runs an attestation by hand.
  - New `warewulfd` routes `/tpm/nonce/{wwid}`, `/tpm/quote/{wwid}` and
    `/tpm/confirm/{wwid}`.
  - `wwctl node status` shows how each node's last request was authenticated
    (`TPM`, `ASSET`, or `TPM-FAIL`).
  - `wwctl clean` removes the TPM state of deleted nodes.
