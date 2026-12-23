- warewulfd now rejects a request for a secured runtime or system overlay from
  a non-privileged port with `403 Forbidden` rather than `401 Unauthorized`,
  matching `/files/`.
