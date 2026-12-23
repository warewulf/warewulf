- An unset or null `warewulf:secure` (`secure:` or `secure: ~`) now means
  `true`, the default. A null previously meant `false`, and `wwctl upgrade
  config` does not keep that meaning. Set `secure: false` to keep the old
  behavior. An empty list (`secure: []`) secures no routes.
