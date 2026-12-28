==================
Upgrading Warewulf
==================

New versions of Warewulf might introduce changes to ``warewulf.conf`` and
``nodes.conf``. The ``wwctl upgrade`` command can help ease the transition
between versions.

.. note::

   ``wwctl upgrade`` will back up any files before it changes them (to
   ``<name>-old``) but it is good practice to back up your configuration
   manually.

.. code-block:: console

   # wwctl upgrade config
   # wwctl upgrade nodes --add-defaults --replace-overlays

Both upgrade commands support specifying ``--output-path=-`` to print the
upgraded configuration file to standard out for inspection before replacing the
configuration files.

Comments in the configuration files are carried over to the upgraded files. A
comment on a setting that the upgrade renames or removes can't be placed, so
the upgrade prints a warning with the comment's text instead, and the comment
remains in the ``<name>-old`` backup.

Two-stage boot images
=====================

Images that use two-stage boot carry Warewulf's dracut module, from the
``warewulf-dracut`` package, in their initramfs. Keep that package at the same
version as the Warewulf server: after upgrading the server, install the matching
``warewulf-dracut`` in each such image and rebuild its initramfs, as described
in :ref:`booting with dracut`. Rebuilding overlays does not update the
initramfs.

Per-service host overlays
=========================

Warewulf no longer applies a single ``host`` overlay implicitly. Each service
configured by ``wwctl configure`` applies only the host overlays listed in its
``overlays`` key in ``warewulf.conf``:

.. code-block:: yaml

   dhcp:
     overlays: dhcpd
   tftp:
     overlays: tftproot
   nfs:
     overlays: nfsd
   ssh:
     overlays: ssh.wwctl
   hostfile:
     overlays: hosts

There are no defaults for these keys. A service with no ``overlays`` listed is
skipped with a warning, and its configuration files (for example
``dhcpd.conf``, ``/etc/exports``, ``/etc/hosts``, or ``grub.cfg``) are no
longer updated.

Package upgrades do not replace an existing ``warewulf.conf``, so run ``wwctl
upgrade config`` after upgrading to add the recommended ``overlays`` for each
service, then re-run ``wwctl configure --all``.

If a site ``host`` overlay is still present, ``wwctl upgrade config`` also appends
``host`` to each service's ``overlays`` so that its customizations continue to
be applied. Move those customizations into the overlay for the relevant service
and remove the ``host`` entries. See :ref:`host-overlays`.

Hardware addresses
==================

Starting with Warewulf v4.7.3, every ``hwaddr`` in ``nodes.conf`` must be a
valid MAC address. Valid addresses in any notation are read and rendered in
lower-case, colon-separated form. When ``wwctl`` or ``warewulfd`` reads any
other value, it logs a warning with its line number and treats the network
device as having no hardware address; the value is dropped the next time
``nodes.conf`` is saved. ``wwctl upgrade nodes`` removes each invalid
``hwaddr``, logging the node or profile, network device, and value it removed,
and rewrites valid addresses in canonical form:

.. code-block:: console

   # wwctl upgrade nodes --add-defaults --replace-overlays --output-path=- | less
   # wwctl upgrade nodes --add-defaults --replace-overlays

Afterwards, set the correct address for each affected network device, on the
node or the profile that the log names:

.. code-block:: console

   # wwctl node set <node> --netname=<netdev> --hwaddr=<address>
   # wwctl profile set <profile> --netname=<netdev> --hwaddr=<address>

TLS on by default
=================

From Warewulf v4.8.0, ``warewulf:tls`` defaults to ``true``. Package upgrades do
not replace an existing ``warewulf.conf``, so a site that never set ``tls``
changes from plain HTTP to TLS on upgrade:

* ``warewulfd`` creates a key and self-signed certificate in
  ``/etc/warewulf/tls/`` when it starts, if none exist, and serves HTTPS on
  ``warewulf:tls port`` (default ``9874``). Make sure the firewall permits that
  port; the ``warewulf`` ``firewalld`` service opens it.
* ``warewulfd`` refuses the runtime overlay over plain HTTP. Running nodes learn
  about TLS, and receive the certificate, from the system overlay, so they stop
  receiving runtime overlay updates until their overlays are rebuilt and they
  are rebooted:

  .. code-block:: console

     # wwctl overlay build
     # wwctl power cycle <nodes>

  Until a node is rebooted, it keeps running with TLS disabled, and no longer
  receives runtime overlay updates from ``warewulfd``. Reboot nodes promptly to
  enable TLS on them.

To keep the previous behaviour, set ``tls: false`` under ``warewulf:``. Nodes
then cannot verify the server, and ``warewulfd``, ``wwctl configure``, and
``wwctl check`` warn. See :doc:`security`.
