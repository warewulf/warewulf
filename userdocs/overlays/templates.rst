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

Decrypts a ``WWVAULT`` ciphertext using the password for the vault ID embedded
in that ciphertext. During rendering, vault passwords are read from a JSON file
named by the ``WW_VAULT_PASSWORD_FILE`` environment variable or the ``vault
password file`` setting in ``warewulf.conf``, falling back to the
``WW_VAULT_PASSWORDS`` environment variable. The file must be a regular file
and must not be accessible by group or others; use ``chmod 600``.

.. code-block::

   DB_USER=admin
   DB_PASSWORD={{ decrypt "WWVAULT[v1:production:BASE64_DATA]" }}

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
   ``WW_VAULT_PASSWORDS``, into rendered output.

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

Encrypting secrets for templates
--------------------------------

Use ``wwctl vault encrypt`` to produce a ciphertext. The vault ID selects
which password encrypts the value; the same vault ID must have a password
configured wherever the template is rendered. A vault ID may contain any
printable character except ``[``, ``]``, and ``:``.

The workflow is inspired by `Ansible Vault
<https://docs.ansible.com/ansible/latest/vault_guide/index.html>`_: a named
vault ID selects the password, and secrets are encrypted in place. The
ciphertext format is Warewulf's own, so values are not interchangeable
with Ansible Vault.

Standard input holds a single line. Input beyond the first line is an error
rather than being ignored, so a multi-line pipe is reported instead of
encrypting only its first line. Use ``--file`` for multi-line values, or
``--file -`` to read all of standard input, byte for byte. When standard input
is a terminal, ``wwctl vault encrypt`` reads the plaintext without echo, since
the value is a secret; piped input is unaffected.

Passwords can be read from a JSON file. The file must be a regular file and
must not be accessible by group or others. It maps vault IDs to passwords:

.. code-block:: json

   {
       "default": "password1",
       "production": "password2"
   }

.. code-block::

   chmod 600 /etc/warewulf/vault-passwords.json
   wwctl vault encrypt --vault-password-file /etc/warewulf/vault-passwords.json production

Configure the file once for all commands and template rendering with an
absolute path:

.. code-block:: yaml

   warewulf:
     vault password file: /etc/warewulf/vault-passwords.json

Alternatively, export the passwords as JSON:

.. code-block::

   export WW_VAULT_PASSWORDS='{
       "default": "password1",
       "production": "password2"
   }'
   wwctl vault encrypt production

If none of these is configured, ``wwctl vault encrypt`` and ``wwctl vault
decrypt`` prompt for the password without echo. Otherwise the command reports
which source it used, and the vault ID, on standard error, so the printed value
stays clean on standard output. The order is the flag, then
``WW_VAULT_PASSWORD_FILE``, then the ``warewulf.conf`` setting, then
``WW_VAULT_PASSWORDS``, and finally the prompt.

.. warning::

   Quote the variable and use ``printf``, not ``echo``. An unquoted or
   ``echo``-ed value is subject to word splitting and pathname expansion, so a
   plaintext containing ``*``, ``?`` or ``[`` reaches ``wwctl vault encrypt``
   altered, and the resulting ciphertext decrypts to something other than what
   was typed.

The ciphertext is printed to standard output, so it can be committed in place
of the plaintext:

.. code-block::

   DB_PASSWORD={{ decrypt "WWVAULT[v1:production:BASE64_DATA]" }}

To inspect a value, use ``wwctl vault decrypt``. The vault ID is read from the
ciphertext, so no argument is needed:

.. code-block::

   printf '%s\n' "$CIPHERTEXT" | wwctl vault decrypt

.. warning::

   Every ``WWVAULT`` ciphertext contains ``[``, which is a pathname expansion
   metacharacter. ``echo $CIPHERTEXT | wwctl vault decrypt`` therefore expands
   against the filesystem before ``wwctl vault decrypt`` sees it: with a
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
         vault:
           db_password: 'WWVAULT[v1:production:PROFILE_CIPHERTEXT]'
   nodes:
     node001:
       profiles:
         - db-nodes
     node002:
       profiles:
         - db-nodes
       resources:
         vault:
           db_password: 'WWVAULT[v1:production:NODE_CIPHERTEXT]'

The template can look up the resource and decrypt it. Guarding the lookup makes
a missing resource produce a decryption error rather than an ``index of nil
pointer`` template error.

.. code-block::

   {{- $ciphertext := "" -}}
   {{- with .Resources -}}
   {{- with index . "vault" -}}
   {{- $ciphertext = index . "db_password" -}}
   {{- end -}}
   {{- end -}}
   DB_PASSWORD={{ decrypt $ciphertext }}

A template can also be encrypted as a whole. ``wwctl vault encrypt --file``
reads a plaintext file and writes the ciphertext to standard output, leaving
the input untouched. ``--file -`` reads all of standard input instead, so a
template can be piped without a temporary file:

.. code-block::

   wwctl vault encrypt --file app.conf production > app.conf.ww
   cat app.conf | wwctl vault encrypt --file - production > app.conf.ww

A ``.ww`` file whose entire content is a ciphertext is decrypted before it is
parsed during rendering. To restore the plaintext:

.. code-block::

   wwctl vault decrypt --file app.conf.ww > app.conf
