- `wwctl overlay import --parents` now creates missing parent directories with
  mode 0755 rather than deriving it from the imported file, so a private file
  no longer makes private parent directories. #2400
