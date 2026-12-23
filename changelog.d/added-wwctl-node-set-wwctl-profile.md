- `wwctl node set` and `wwctl profile set` now display a per-field
  before/after diff of the changes they are about to apply before prompting
  for confirmation. Nodes (or profiles) receiving identical changes are
  grouped onto a single header. Suppressed by `-y`/`--yes`.
