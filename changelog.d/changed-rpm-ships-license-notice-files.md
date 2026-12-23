- The RPM ships the license and notice files of its bundled Go dependencies
  (and the source of those under MPL-2.0), under `third-party/` in its
  documentation directory, along with `LICENSE_DEPENDENCIES.md`, and its
  `License:` lists their licenses. Both are now generated into the source
  tarball by `make dist`, and `LICENSE_DEPENDENCIES.md` is no longer kept in
  git. `make licensecheck` checks that every dependency uses an allowed
  license.
