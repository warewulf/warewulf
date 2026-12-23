- `warewulf:secure files` is deprecated; include or omit `files` in
  `warewulf:secure` instead. Warewulf still honors it, and `wwctl upgrade
  config` folds it into `warewulf:secure`. `all` with `secure files: false`
  becomes `[runtime, system]`, which does not include routes added in later
  releases.
