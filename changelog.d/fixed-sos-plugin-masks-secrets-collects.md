- The sos plugin now masks secrets it collects: IPMI passwords, API user
  password hashes, and any key named like password/passwd/secret/token in
  `/etc/warewulf/` files (YAML and JSON) and in `wwctl node list -a` /
  `wwctl profile list -a` output (including tags, network tags, and
  resources). Boolean values are kept.
