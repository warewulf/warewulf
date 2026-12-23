- `GET /api/overlays/{name}/file?render={node}` now returns `render_type`
  (`plain`, `multi_file`, `symlink`, or `aborted`), `render_files`, and
  `symlink_target` fields describing the rendered output. The `contents` field
  is unchanged.
