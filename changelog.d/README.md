# Changelog fragments

Each change that users will notice is recorded in this directory as a file of
its own, a *fragment*. When a release is made, `scripts/changelog.sh` collects
the fragments into a new section of [CHANGELOG.md](../CHANGELOG.md) and
removes them. Because a fragment is its own file, it travels with its commit:
rebases and cherry-picks (including backports) carry it without conflicts.

[CONTRIBUTING.md](../CONTRIBUTING.md) describes which changes need an entry.

## Adding a fragment

Name the file `<section>-<name>.md`.

- `<section>` is the changelog heading the entry goes under: `added`,
  `changed`, `removed`, `fixed`, `security`, or `dependencies`.
- `<name>` is anything that keeps the filename unique, such as the issue number
  or a few words: `fixed-2099.md`, `changed-sos-masks-secrets.md`.

Write the entry as it will appear in the changelog, as a Markdown list item.
Describe the change for users, not the implementation, and cite the issue it
addresses, or the pull request if there is no issue:

```markdown
- `wwctl overlay edit` creates a new overlay file with the default permissions
  (honouring the umask) instead of mode 0600. #1416
```

A fragment may hold more than one item, and items may have nested lists. A
`security` fragment names the advisory and CVE IDs.

CI checks that every pull request adds or updates a fragment, and that its name
starts with a known section. A pull request that needs no entry is labeled
`nochangelog`. To change an entry that is not yet released, edit its fragment;
`CHANGELOG.md` itself is changed only when a release is made.

## Previewing and releasing

`scripts/changelog.sh preview` prints the unreleased changes as they will
appear in `CHANGELOG.md`, with each section's entries sorted by filename.
[RELEASE.md](../RELEASE.md) describes how `scripts/changelog.sh release` is
used to make a release.
