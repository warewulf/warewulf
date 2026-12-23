- `wwclient` reads the `warewulf.conf` that the `wwinit` overlay puts on the
  node at `/etc/warewulf/warewulf.conf`. It looked under the server's
  `SYSCONFDIR` instead, so it failed to start on nodes of a server built with
  another prefix, such as `PREFIX=/usr/local`. The `wwclient` overlay sets this
  path as the default `WAREWULFCONF`, so a `WAREWULFCONF` set in
  `/etc/default/wwclient` still takes precedence. #1920
