- Groups are now available for targeting sets of nodes in `wwctl` commands.
  Declared via a `groups:` field on individual nodes or profiles (the two
  sources are additive). Reference a group from the command line with the
  `@` prefix, for example `wwctl power reset @rack1`. `@all` is reserved
  and always expands to every defined node (unless explicitly excluded
  with `~all`).
