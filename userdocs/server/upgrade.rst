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
