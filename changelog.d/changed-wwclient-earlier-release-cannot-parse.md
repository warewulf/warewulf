- wwclient from an earlier release cannot parse `warewulf:secure` as `all` or
  a list, which `wwctl upgrade config` may write. Nodes receive the server's
  `warewulf.conf` through the `wwinit` overlay, so a site-cloned `wwclient`
  overlay still carries the earlier wwclient and fails to start. Rebuild or
  delete any site-cloned `wwclient` overlay before using these forms.
