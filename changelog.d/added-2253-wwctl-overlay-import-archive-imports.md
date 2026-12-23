- `wwctl overlay import --archive` imports an exported overlay artifact as a
  new overlay. Archive symlinks whose target contains `..` after another path
  component are rejected. #2253 #2295
