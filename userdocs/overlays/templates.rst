.. _templates:

=========
Templates
=========

Templates (denoted in overlays with a ``.ww`` suffix) allow you to create
dynamic configuration specifically for the node that it is applied to. Templates
have access to all metadata from the node registry (``nodes.conf``) and much of
the server configuration (``warewulf.conf``), and can also reference and import
files from the server file system.

Warewulf uses the ``text/template`` engine to facilitate implementing dynamic
content. This template format is documented at `pkg.go.dev/text/template.
<https://pkg.go.dev/text/template>`_

.. note::

   When the template is rendered within a built overlay image, the ``.ww`` will
   be dropped, so ``/etc/hosts.ww`` will end up being ``/etc/hosts``.
   Other characters in the filename are preserved, including literal backslashes
   in systemd unit names such as ``mnt-test\x2dmount.mount``.

Non-Overlay Templates
=====================

Most Warewulf templates are included in overlays, but there are a few
non-overlay templates as well.

* ``/etc/warewulf/ipxe/``: includes iPXE script templates to direct iPXE during
  the network boot process.
* ``/etc/warewulf/grub/``: includes GRUB script templates to direct GRUB during
  the network boot process.
* ``/usr/share/warewulf/bmc/``: includes templates to generate BMC control
  commands for the ``wwctl power``, ``wwctl sensor``, and ``wwctl console``
  commands.

Template documentation
======================

Templates can include documentation to be included in the output of ``wwctl overlay info``.

.. code::

   {{/* wwdoc: Your documentation text */}}

New templates should include a ``wwdoc`` comment. To test a template, see
:ref:`writing-tests`.

Template variables
==================

Overlay templates have access to a number of variables that provide information
about the server configuration, the node being provisioned, and all nodes in the
cluster. An example of the variables available, and their use, is included with
Warewulf in the ``tstruct.ww`` template of the ``debug`` overlay.

Variables used in an overlay template can be documented by adding a comment to
the template with the form ``{{/* .My.Var: Your help text */}}``. Variable help
text defined in a comment replaces that variable's default help text in the
output of ``wwctl overlay info``.

Template functions
==================

Warewulf templates have access to a number of functions that assist in creating
more dynamic and expressive templates.

Default functions
-----------------

``text/template`` includes a number of `default functions
<https://pkg.go.dev/text/template#hdr-Functions>`_ that are available during
Warewulf template processing.

Sprig
-----

Supplementing the default functions, Warewulf templates also have access to
`Sprig functions.`_

.. _Sprig functions.: https://masterminds.github.io/sprig/

Include
-------

Reads content from the given file into the template. If the file does not begin
with ``/`` it is considered relative to ``Paths.Sysconfdir``.

.. code-block::

   {{ Include "/root/.ssh/authorized_keys" }}

IncludeFrom
-----------

Reads content from the given file from the given image into the template.

.. code-block::

   {{ IncludeFrom $.ImageName "/etc/passwd" }}

IncludeBlock
------------

Reads content from the given file into the template, stopping when the provided
abort string is found.

.. code-block::
  
   {{ IncludeBlock "/etc/hosts" "# Do not edit after this line" }}

.. _importLink:

ImportLink
----------

Causes the processed template file to become a symlink to the same target as the
referenced symlink.

.. code-block::

   {{- ImportLink "/etc/localtime" -}}

When paired with ``file``, ``ImportLink`` can create multiple symlinks from a
single template.

.. code-block::

   {{- file "/etc/localtime-link1" -}}
   {{- ImportLink "/etc/localtime" -}}
   {{- file "/etc/localtime-link2" -}}
   {{- ImportLink "/etc/localtime" -}}

basename
--------

Returns the base name of the given path.

.. code-block::

   {{- range $type, $name := $.Tftp.IpxeBinaries }}
    if option architecture-type = {{ $type }} {
        filename "/warewulf/{{ basename $name }}";
    }
   {{- end }}

inc / dec
---------

Add or subtract one from an integer, e.g. to number items from one instead of
zero.

.. code-block::

   {{- range $i, $profile := .Profiles }}
   profile{{ inc $i }}={{ $profile }}
   {{- end }}

decrypt
-------

Decrypts a ``WWENC`` ciphertext using the password for the label embedded
in that ciphertext. This is only needed for a ciphertext written literally into
the template text; ciphertexts in node and profile data are decrypted
automatically before rendering.

During rendering, passwords are read from a JSON file named by the
``WW_ENCRYPTION_PASSWORD_FILE`` environment variable or the ``encryption
password file`` setting in ``warewulf.conf``, falling back to the
``WW_ENCRYPTION_PASSWORDS`` environment variable. The file must be a regular
file and must not be accessible by group or others; use ``chmod 600``.

.. code-block::

   DB_USER=admin
   DB_PASSWORD={{ decrypt "WWENC[v1:production:BASE64_DATA]" }}

Templates that are neither encrypted as a whole nor call ``decrypt`` do not
require a password source to be configured. If decryption fails, template
rendering returns an error.

This protects secrets committed to version control. Rendered overlays contain
the plaintext, as they do for other template-generated values.

Key derivation is deliberately expensive. Derived keys are cached per
process and keyed by the salt in the ciphertext, so a ciphertext shared by
many nodes is derived once. A distinct ciphertext per node still costs one
derivation per node.

.. warning::

   Overlay templates are trusted input. The template function map includes
   Sprig's ``env`` and ``expandenv`` functions. A template can therefore write
   environment variables available to Warewulf, including
   ``WW_ENCRYPTION_PASSWORDS``, into rendered output.

file
----

Write the content from the template to the specified file name. May be specified
more than once in a template to write content to multiple files.

When no ``file`` call is present, all template output is written to the
**default output path**: the template filename with the ``.ww`` suffix stripped
(e.g., ``/etc/hosts.ww`` → ``/etc/hosts``).

When one or more ``file`` calls are present, each call redirects subsequent
template output to that named file. Any content rendered before the first
``file`` call is not written to disk. A ``softlink`` or ``ImportLink`` placed
before any ``file`` call still applies to the default output path and is
written to disk even when named files are also present.

.. code-block::

   {{- range $devname, $netdev := .NetDevs }}
   {{- $filename := print "ifcfg-" $devname ".conf" }}
   {{- file $filename -}}
   {{/* content here */}}
   {{- end }}

.. _softlink:

softlink
--------

Causes the processed template file to become a symlink to the referenced target.

.. code-block::
  
   {{- printf "%s/%s" "/usr/share/zoneinfo" .Tags.localtime | softlink -}}

When paired with ``file``, ``softlink`` can create multiple symlinks from a
single template.

.. _readlink:

readlink
--------

Equivalent to ``filepath.EvalSymlinks``. Returns the target path of a named
symlink.

.. code-block::

   {{ readlink "/etc/localtime" }}

IgnitionJson
------------

Generates JSON suitable for use by Ignition to create partitions and file
systems, from the data stored in a node's native ``disks`` and ``filesystems``
fields.

.. code-block::

   {{ IgnitionJson }}

abort
-----

Immediately aborts processing the template and does not write a file.

.. code-block::

   {{- abort -}}

Use ``abort`` when the data a template needs is missing, rather than writing an
empty file. For example, the ``wwinit`` overlay writes ``warewulf.crt`` only when
the server certificate exists:

.. code-block::

   {{- $crt := Include "tls/warewulf.crt" -}}
   {{- if eq $crt "" -}}
   {{ abort }}
   {{- else -}}
   {{ $crt }}
   {{- end -}}

nobackup
--------

   Disables the creation of a backup file when replacing files with the current
   template.

.. code-block::

   {{- nobackup -}}

.. _UniqueField:

UniqueField
-----------

Returns a filtered version of a multi-line input string. Input is expected to be
a field-separated format with one record per line (terminated by ``\n``). Order of
lines is preserved, with the first matching line taking precedence.

For example, the following template snippet has been used in the ``syncuser`` overlay
to generate a combined ``/etc/passwd``.

.. code-block::

   {{
       printf "%s\n%s" 
           (IncludeFrom $.ImageName "/etc/passwd" | trim)
           (Include (printf "%s/%s" .Paths.Sysconfdir "passwd") | trim)
       | UniqueField ":" 0 | trim
   }}

SystemdEscape
-------------

Escapes a string for use in a systemd unit file.

Escape rules are documented at `systemd.unit. <https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html#String%20Escaping%20for%20Inclusion%20in%20Unit%20Names>`_

SystemdEscapePath
-----------------

Escapes a path for use in a systemd unit file.

.. code-block::

   {{- file (print ($fs.path | SystemdEscapePath) ".mount") -}}

Escape rules are documented at `systemd.unit. <https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html#String%20Escaping%20for%20Inclusion%20in%20Unit%20Names>`_


Examples
========

Many example templates are included in the distribution overlays. The ``debug``
template also includes a ``tstruct.ww`` template that includes much of the
available metadata.

.. code-block:: shell

   wwctl overlay show debug tstruct.ww
   wwctl overlay show debug tstruct.ww --render=n1

Node-Specific Files
-------------------

Sometimes there is the need to have specific files for each cluster node which
can't be generated by a template (e.g., a per-node Kerberos keytab). You can
include these files with following template:

.. code-block::

   {{ Include (printf "/srv/%s/%s" .Id "payload") }}

.. _encrypting-secrets:

Encrypting secrets for templates
================================

Use ``wwctl encrypt`` to produce a ciphertext. The label selects
which password encrypts the value; the same label must have a password
configured wherever the template is rendered. A label may contain any
printable character except ``[``, ``]``, and ``:``.

The workflow is inspired by `Ansible Vault
<https://docs.ansible.com/ansible/latest/vault_guide/index.html>`_: a named
label selects the password, and secrets are encrypted in place. The
ciphertext format is Warewulf's own, so values are not interchangeable
with Ansible Vault. The ``WWENC`` prefix stands for encryption, not encoding:
the payload is authenticated ciphertext, and the format is unrelated to SOPS.

Standard input holds a single line. Input beyond the first line is an error
rather than being ignored, so a multi-line pipe is reported instead of
encrypting only its first line. Use ``--file`` for multi-line values, or
``--file -`` to read all of standard input, byte for byte. When reading the
single line from a terminal, ``wwctl encrypt`` reads the plaintext without
echo, since the value is a secret; piped input is unaffected.

Passwords can be read from a JSON file. The file must be a regular file and
must not be accessible by group or others. It maps labels to passwords:

.. code-block:: json

   {
       "default": "password1",
       "production": "password2"
   }

.. code-block::

   chmod 600 /etc/warewulf/encryption-passwords.json
   wwctl encrypt --password-file \
       /etc/warewulf/encryption-passwords.json production

Configure the file once for all commands and template rendering:

.. code-block:: yaml

   warewulf:
     encryption password file: /etc/warewulf/encryption-passwords.json

Alternatively, export the passwords as JSON:

.. code-block::

   export WW_ENCRYPTION_PASSWORDS='{
       "default": "password1",
       "production": "password2"
   }'
   wwctl encrypt production

If none of these is configured, ``wwctl encrypt`` and ``wwctl decrypt`` prompt
for the password without echo. Otherwise the command reports which source it
used, and the label, on standard error, so the printed value stays clean on
standard output. The order is the flag, then
``WW_ENCRYPTION_PASSWORD_FILE``, then the ``warewulf.conf`` setting, then
``WW_ENCRYPTION_PASSWORDS``, and finally the prompt. Template rendering
applies the same order without the flag and the prompt.

.. warning::

   Quote the variable and use ``printf``, not ``echo``. An unquoted or
   ``echo``-ed value is subject to word splitting and pathname expansion, so a
   plaintext containing ``*``, ``?`` or ``[`` reaches ``wwctl encrypt``
   altered, and the resulting ciphertext decrypts to something other than what
   was typed.

The ciphertext is printed to standard output, so it can be committed in place
of the plaintext. Use command substitution to set it directly; the plaintext is
prompted without echo, and only the ciphertext reaches the shell command line:

.. code-block::

   wwctl node set node001 --tagadd db_password="$(wwctl encrypt production)"
   wwctl node set node001 --ipmipass="$(wwctl encrypt production)"
   wwctl profile set default --tagadd db_password="$(wwctl encrypt production)"

Resources have no set flag. Encrypt the value, then paste the ciphertext into
the resource with ``wwctl node edit`` or ``wwctl profile edit``.

The result in node or profile data is a normal ciphertext value:

.. code-block:: yaml

   nodes:
     node001:
       tags:
         db_password: 'WWENC[v1:production:BASE64_DATA]'

.. code-block::

   DB_PASSWORD={{ .Tags.db_password }}

During rendering, Warewulf decrypts ciphertexts in the node's ``Tags``,
``Resources``, and IPMI password before the template runs. The template sees
plaintext, so conditions, comparisons and filters behave as they would with an
unencrypted value:

.. code-block::

   {{- if eq .Tags.db_password "secret" -}}
   ...
   {{- end }}

Automatic decryption covers the ``Tags`` map on the node or profile, the
``Tags`` maps on network devices and IPMI, the IPMI password, and string
values under ``Resources`` at any depth. Profile values are covered after the
node expands them. Decryption applies to a value that is exactly one
ciphertext. A ciphertext embedded in a longer string stays unchanged, unless
the value begins with ``WWENC[``: a value with that prefix is always treated
as a ciphertext, so a truncated or otherwise malformed one fails the render
instead of passing through literally. Map keys are not decrypted, and neither
are non-string fields.

For node and profile data, store ciphertexts in tags, ``resources``, or the
IPMI password; other built-in attributes are not supported storage locations.
Warewulf reads the IPMI password for ``wwctl power``, ``wwctl node console``,
``wwctl node sensors``, and the ``wwinit`` overlay, so those decrypt it before
use. Other built-in attributes have fixed meanings to Warewulf: the image name
and kernel version select what to boot, and kernel arguments are passed to the
node.

Migrating existing plaintext
----------------------------

To replace plaintext values already in ``nodes.conf``, select each value by its
field name and the encryption label. ``--field-with-label`` is repeatable; the
label follows the last colon:

.. code-block::

   wwctl node encrypt --field-with-label 'Tags[db_password]:production'
   wwctl node encrypt --field-with-label 'Ipmi.Password:production'
   wwctl profile encrypt --field-with-label 'Tags[db_password]:production'

The field names are the ones printed by ``wwctl node list`` and
``wwctl profile list``. Supported fields are the node or profile tags, IPMI
tags, network device tags, the IPMI password, and string resources. A
structured resource cannot be encrypted in place; use ``wwctl node edit`` or
``wwctl profile edit``.

Node migration only reads values set on the node itself. A value inherited from
a profile is encrypted once on the profile. Already encrypted values are
skipped, so the command can be run again. A malformed ciphertext is an error
rather than a skipped value. A value that begins with ``WWENC[`` counts as a
ciphertext even when it is truncated, so a lost closing bracket is an error
rather than a value to encrypt again.

The previous file is kept as ``<output-path>-old`` with mode ``0600``; an
existing backup is not replaced, because it holds the first plaintext state.
Use ``-i``/``--input-path`` and ``-o``/``--output-path`` to work on other files
than the configured ``nodes.conf``.

Because decryption happens before rendering, a missing or wrong password, or
a corrupted ciphertext, fails the render of that node even if no template reads
the value. The error names the node, and password failures name the label.

A ciphertext written literally into template text is not data, so it is not
decrypted automatically. Use the function for it:

.. code-block::

   DB_PASSWORD={{ decrypt "WWENC[v1:production:BASE64_DATA]" }}

The function also decrypts a string outside the automatic scope, such as a
value from ``AllNodes``, a built-in attribute other than the IPMI password, a
``warewulf.conf`` field, or a map key. It only accepts a complete ciphertext.
If the value was already decrypted by the data walk, ``decrypt`` reports a
malformed ciphertext, since it receives plaintext. Calling it does not make a
built-in a supported storage location; the IPMI password is the only built-in
that Warewulf decrypts on its own.

To inspect a value, use ``wwctl decrypt``. The label is read from the
ciphertext, so no argument is needed:

.. code-block::

   printf '%s\n' "$CIPHERTEXT" | wwctl decrypt

.. warning::

   Every ``WWENC`` ciphertext contains ``[``, which is a pathname expansion
   metacharacter. ``echo $CIPHERTEXT | wwctl decrypt`` therefore expands
   against the filesystem before ``wwctl decrypt`` sees it: with a
   matching file in the current directory it decrypts the wrong thing, and
   without one the shell leaves the string intact, so the bug appears only
   sometimes. Always use ``printf '%s\n' "$CIPHERTEXT"``.

If the password comes from the environment, ``sudo`` drops it by default. Use
``sudo -E`` or pass the variable explicitly when running ``wwctl`` as root. A
password file named in ``warewulf.conf`` is not affected.

A ciphertext can be stored in a node or profile ``resources`` entry. Nodes
inherit profile resources, and a node's resource can override the profile's
value. This lets one template use a shared ciphertext for a profile, or a
different ciphertext for each node.

.. code-block::

   nodeprofiles:
     db-nodes:
       resources:
         secrets:
           db_password: 'WWENC[v1:production:PROFILE_CIPHERTEXT]'
   nodes:
     node001:
       profiles:
         - db-nodes
     node002:
       profiles:
         - db-nodes
       resources:
         secrets:
           db_password: 'WWENC[v1:production:NODE_CIPHERTEXT]'

The value is decrypted with the rest of the node data, so the template prints
it directly. Guard the lookup, because an absent resource still fails with
``index of nil pointer`` rather than rendering as empty:

.. code-block::

   {{- $value := "" -}}
   {{- with .Resources -}}
   {{- with index . "secrets" -}}
   {{- $value = index . "db_password" -}}
   {{- end -}}
   {{- end -}}
   DB_PASSWORD={{ $value }}

A template can also be encrypted as a whole. ``wwctl encrypt --file``
reads a plaintext file and writes the ciphertext to standard output, leaving
the input untouched. ``--file -`` reads all of standard input instead, so a
template can be piped without a temporary file:

.. code-block::

   wwctl encrypt --file app.conf production > app.conf.ww
   cat app.conf | wwctl encrypt --file - production > app.conf.ww

A ``.ww`` file whose entire content is a ciphertext is decrypted before it is
parsed during rendering. To restore the plaintext:

.. code-block::

   wwctl decrypt --file app.conf.ww > app.conf

Rotating passwords and secrets
------------------------------

There is no automatic re-encryption. To change the password for a label,
decrypt each ciphertext with the old password and encrypt the plaintext again
with the new one. For one value:

.. code-block::

   printf '%s\n' "$CIPHERTEXT" | wwctl decrypt --password-file old.json |
     wwctl encrypt --password-file new.json production-2026

For a whole-file template:

.. code-block::

   wwctl decrypt --password-file old.json --file app.conf.ww |
     wwctl encrypt --password-file new.json --file - production-2026 \
     > app.conf.ww.new

Changing the password for an existing label breaks every ciphertext that still
carries it. To rotate without breaking rendering, add a new label with the new
password, keep both entries in the password file used for rendering,
re-encrypt existing values under the new label, and remove the old entry after
no ciphertext uses it. The label is authenticated, so it cannot be edited in an
existing ciphertext. Ciphertexts in git history remain readable to anyone who
kept the old password.

``wwctl node encrypt`` and ``wwctl profile encrypt`` migrate plaintext values.
They skip existing ciphertexts and do not re-encrypt them.

Rotating the secret itself does not invalidate the old ciphertext in git
history. Encrypt the new plaintext under the same label, replace the stored
ciphertext, and rotate the secret at its source. The old ciphertext remains
readable to anyone who still has the label password.

Compared with Ansible Vault
---------------------------

The workflow is modeled on Ansible Vault, and encrypted values behave the same
way: they are decrypted before use, so templates and conditions see plaintext,
and labels select the password. ``wwctl encrypt`` and ``wwctl decrypt``
correspond to ``ansible-vault encrypt_string`` and ``ansible-vault decrypt``.
Decrypting a whole template with ``--file`` corresponds to decrypting a
vaulted file.

The differences:

* The format is Warewulf's own. Ciphertexts are not interchangeable with
  Ansible Vault, and there is no ``!vault`` YAML tag. A ciphertext is a plain
  YAML string.
* Decryption is eager. Ansible decrypts a vaulted variable when a task
  accesses it, so an unused broken value goes unnoticed. Warewulf decrypts
  everything reachable from the rendered node up front, so a broken value
  fails the render even when unused.
* The scope is the data of the rendered node. Ansible applies vault decryption
  to every variable from every source; Warewulf does not decrypt
  ``warewulf.conf``, other nodes (``AllNodes``), or values produced inside the
  template.
* A whole-file encrypted template is decrypted when it is read for rendering,
  not when it is loaded, so no password is needed until a render touches it.

Trade-offs
----------

Transparent decryption gives simple templates. A secret is used like any other
value, including in conditions, comparisons, and paths built from it, and
ciphertexts can be committed as they are.

The cost is an early failure. The passwords for every label present in the
rendered node must be available to every render, whether the template uses
those values or not, and a corrupted value blocks the build of that node. The
decrypted plaintext also exists in memory during the render and in the rendered
output, which is inherent to producing plaintext at all.
