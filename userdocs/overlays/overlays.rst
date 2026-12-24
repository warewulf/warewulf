========
Overlays
========

Warewulf supplements provisioned OS images with an "overlay" system. Overlays
are collections of files and :ref:`templates` that are rendered
and built per-node and then applied over the image during the provisioning
process.

Overlays are the primary mechanism for adding functionality to Warewulf. Much of
even core functionality in Warewulf is implemented as distribution overlays, and
this flexibility is also available for local, custom overlays. By combining
templates with tags, network tags, and resources, the node registry
(``nodes.conf``) can become an expressive metadata store for arbitrary cluster
node configuration.

You can list the available overlays with ``wwctl overlay list``, and the files
within the overlays with ``wwctl overlay list --all``.

.. code-block:: console

   # wwctl overlay list --all fstab
   OVERLAY NAME  FILES/DIRS    SITE
   ------------  ----------    ----
   fstab         etc/          false
   fstab         etc/fstab.ww  false

Tracing Overlay File Sources
----------------------------

Use ``wwctl overlay blame`` to show which configured overlays contribute files
to a node. This is useful when a node receives the same path from multiple
overlays, or when a file is inherited from a profile and it is not obvious which
overlay owns it.

.. code-block:: console

   # wwctl overlay blame n1
   /etc/issue                         issue                [system overlay]
   /etc/systemd/network/10-ww4        systemd.netname      [system overlay]
   /etc/hosts                         hosts                [runtime overlay]

The command uses the node's merged configuration, so overlays inherited from
profiles are included. System overlays are listed first, followed by runtime
overlays, and paths are displayed as they are deployed on the node. If multiple
overlays provide the same deployed path, each contributing overlay is printed on
its own line.

Template files ending in ``.ww`` are evaluated for output path discovery. This
means templates that emit multiple files with ``{{ file "..." }}``, create
symlinks with ``{{ softlink "..." }}``, or abort rendering are reported according
to the paths they would deploy.

Filter the output to a subtree with ``--path-prefix``. Prefix matching is path
boundary aware, so ``/etc`` matches ``/etc/hosts`` but not ``/etc2/file``.

.. code-block:: shell

   wwctl overlay blame --path-prefix /etc/systemd n1

Use ``--path`` to focus on one exact deployed path. This is useful when you know
which file is wrong and need to identify every configured overlay that contributes
that path. Exact matching means ``--path /etc`` does not match ``/etc/hosts``.

.. code-block:: shell

   wwctl overlay blame --path /etc/hosts n1

Use ``--format json`` when the output should be consumed by scripts.

.. code-block:: shell

   wwctl overlay blame --format json n1

The JSON output contains one object per contributing overlay path with the
deployed ``path``, source ``overlay``, and overlay ``context`` (``system`` or
``runtime``).

By default, ``wwctl overlay blame`` reports files, symlinks, and templates. Use
``--show-mode-changes`` to also include directory paths, which can be relevant
when directory modes or ownership are controlled by overlays.

.. code-block:: shell

   wwctl overlay blame --show-mode-changes n1

Overlay Variables
-----------------

The command ``wwctl overlay info`` shows the variables used in an overlay
template, along with the help text for each variable.

.. code-block:: console

   # wwctl overlay info NetworkManager etc/NetworkManager/system-connections/ww4-managed.ww
   VARIABLE                        HELP                                           TYPE    OPTION
   --------                        ----                                           ----    ------
   $netdev.Device                  Set the device for given network               string  --netdev
   $netdev.Gateway                 Set the node's network device gateway          IP      --gateway
   $netdev.Hwaddr                  Set the device's HW address for given network  string  --hwaddr
   $netdev.Ipaddr                  IPv4 address in given network                  IP      --ipaddr
   $netdev.Ipaddr6                 IPv4 address in given network                  IP      --ipaddr
   $netdev.Ipaddr6                 IPv6 address                                   IP      --ipaddr6
   $netdev.MTU                     Set the mtu                                    string  --mtu
   $netdev.OnBoot.BoolDefaultTrue  Enable/disable network device (true/false)     WWbool  --onboot
   $netdev.Tags
   $netdev.Tags.DNSSEARCH
   $netdev.Tags.downdelay
   $netdev.Tags.master
   $netdev.Tags.miimon
   $netdev.Tags.mode
   $netdev.Tags.parent_device
   $netdev.Tags.updelay
   $netdev.Tags.vlan_id
   $netdev.Tags.xmit_hash_policy
   $netdev.Type                    Set device type of given network               string  --type

Pass ``--node`` to resolve template variables against a node's merged
configuration. This adds a ``VALUE`` column for variables that have a single
node-specific value.

.. code-block:: console

   # wwctl overlay info --node n1 issue etc/issue.ww
   VARIABLE         VALUE       OPTION           TYPE                     HELP
   --------         -----       ------           ----                     ----
   .Id              n1                           string
   .ImageName       leap-15.6   --image          string                   Set image name
   .Kernel.Version  6.6.0       --kernelversion  string                   Set kernel version
   .NetDevs         2 entries                    map[string]*node.NetDev
   $netdev.Ipaddr   default=10.0.0.10, ib0=192.168.1.10  --ipaddr  IP     IPv4 address in given network

Variables created inside template loops, such as ``$netdev.Ipaddr`` inside a
``range`` over network devices, are expanded per entry when the source
collection can be identified. Empty collections are reported explicitly, for
example ``<dynamic: .NetDevs has 0 entries>``.

Use ``--render`` with ``--node`` to preview the rendered template without
building or writing an overlay image.

.. code-block:: shell

   wwctl overlay info --node n1 --render issue etc/issue.ww

Use ``--format json`` for machine-readable output.

.. code-block:: shell

   wwctl overlay info --node n1 --format json issue etc/issue.ww

Structure
=========

An overlay is a directory that is applied to the root of a cluster node's
runtime file system. The overlay source directory should contain a single
``rootfs`` directory which represents the actual root directory for the overlay.

.. code-block:: none

  /usr/share/warewulf/overlays/issue
  └── rootfs
      └── etc
          └── issue.ww

Adding Overlays to Nodes
========================

A node or profile can configure an overlay in two different ways:

* An overlay can be configured to apply only during boot, along with the node
  image. These overlays are called **system overlays**.
* An overlay can be configured to also apply periodically while the system is
  running. These overlays are called **runtime overlays**.

.. code-block:: shell

   wwctl profile set default \
     --system-overlays="wwinit,wwclient,fstab,hostname,ssh.host_keys,systemd.netname,NetworkManager" \
     --runtime-overlays="hosts,ssh.authorized_keys"

Multiple overlays can be applied to a single node, and overlays from multiple
profiles are appended together when applied to a single node.

Building Overlays
=================

Overlays are built (e.g., with ``wwctl overlay build``) into compressed overlay
images for distribution to cluster nodes. These images typically match these two
use cases: system and runtime. As such, each cluster node typically has two
overlay images.

.. code-block:: console

   # wwctl overlay build
   Building system overlay image for n1
   Created image for n1 system overlay: /var/lib/warewulf/provision/overlays/n1/__SYSTEM__.img
   Compressed image for n1 system overlay: /var/lib/warewulf/provision/overlays/n1/__SYSTEM__.img.gz
   Building runtime overlay image for n1
   Created image for n1 runtime overlay: /var/lib/warewulf/provision/overlays/n1/__RUNTIME__.img
   Compressed image for n1 runtime overlay: /var/lib/warewulf/provision/overlays/n1/__RUNTIME__.img.gz

Overlay images for multiple nodes are built in parallel. By default, each CPU in
the Warewulf server will build overlays independently. The number of workers can
be specified with the ``--workers`` option.

Warewulf will attempt to build/update overlays as needed (configurable in the
``warewulf.conf``); but not all cases are detected, and manual overlay builds
are often necessary.

Creating and Modifying Overlays
===============================

You can add a new overlay to Warewulf with ``wwctl overlay create``.

.. code-block:: shell

   wwctl overlay create issue

A new overlay is just an empty directory. For it to be useful it needs to
contain some files.

For example, ``wwctl overlay import`` imports files from the Warewulf server
into the overlay.

.. code-block:: shell

   wwctl overlay import --parents issue /etc/issue

This imports ``/etc/issue`` from the Warewulf server into the new ``issue``
overlay.

.. note::

   The ``issue`` overlay already existed as a distribution overlay. Creating one
   shadows the distribution overlay with a new site overlay, allowing for local
   modification.

   Any modification to a distribution overlay first transparently creates a new
   site overlay and applies any changes there: distribution overlays should
   always remain unmodified.

You can also edit a new or existing overlay file in an interactive editor.

.. code-block:: shell

   wwctl overlay edit issue /etc/issue

Use ``wwctl overlay show`` to inspect the content of an overlay file.

.. code-block:: shell

   wwctl overlay show issue /etc/issue

Overlay files that end with ``.ww`` are templates. You can use ``wwctl overlay
show --render=<node>`` to show how a given template file would be rendered for
distribution to a given cluster node.

.. code-block:: shell

   wwctl overlay delete issue /etc/issue
   wwctl overlay import issue /etc/issue /etc/issue.ww
   wwctl overlay show issue /etc/issue.ww --render=n1

More information about templates is available in :ref:`its own section
<templates>`.

The content of the file for the given overlay is displayed with this command.
With the ``--render`` option a template is rendered as it will be rendered for
the given node. The node name is a mandatory argument to the ``--render`` flag,
and must name a defined node.

Use ``--render-host`` to render a template as it will be rendered for the
Warewulf server itself, which is how :ref:`host overlays <host-overlays>` are
built. ``--render`` and ``--render-host`` are mutually exclusive.

.. code-block:: shell

   wwctl overlay show hosts etc/hosts.ww --render-host

Additional information for the file can be suppressed with the ``--quiet``
option.

.. note::

   It is not possible to delete files with an overlay.

.. warning::

   On many modern distributions, ``/bin``, ``/sbin``, ``/lib``, and ``/lib64``
   are symlinks into ``/usr``. An overlay that targets one of these directories
   replaces that symlink with a directory, which can break the node's filesystem
   in subtle ways (including two-stage Dracut boots failing at ``switch_root``).
   Target the real ``/usr`` paths (e.g., ``/usr/lib64``) instead. See
   :ref:`overlay-merged-usr` for details.

Permissions
-----------

Overlay files are distributed to cluster nodes with the same user, group, and
mode that they have on the Warewulf server. Use ``wwctl overlay chown`` and
``wwctl overlay chmod`` to adjust them as necessary.

.. code-block:: shell

   wwctl overlay chown issue /etc/issue.ww root root
   wwctl overlay chmod issue /etc/issue.ww 0644


Distribution Overlays
=====================

Warewulf distinguishes between **distribution** overlays, which are included
with Warewulf, and **site** overlays, which are created or added locally. A site
overlay always takes precedence over a distribution overlay with the same name.
Any modification of a distribution overlay with ``wwctl`` actually makes changes
to an automatically-generated **site** overlay cloned from the distribution
overlay.

Site overlays are often stored at ``/var/lib/warewulf/overlays/``. Distribution
overlays are often stored at ``/usr/share/warewulf/overlays/``. But these paths
are dependent on compilation, distribution, packaging, and configuration
settings.

wwinit
------

The **wwinit** overlay performs initial configuration of the Warewulf node. Its
`wwinit` script runs before ``systemd`` or other init is called and contains all
configurations which are needed to boot.

In particular:

- Configure the loopback interface
- Configure the BMC based on the node's configuration
- Update PAM configuration to allow missing shadow entries
- Relabel the file system for SELinux

Other overlays can place scripts in one of two locations for additional pre-init
provisioning actions:

- **/warewulf/wwinit.d/:** executed in the initial root final system before the
  image is loaded into its final location. In a two-stage boot, these scripts
  are executed in the Dracut initramfs. Scripts run in lexical order; if one
  exits non-zero, the remaining scripts are skipped and the node stops
  booting.

- **/warewulf/init.d/:** executed in the final root file system but before
  calling ``init``.

.. _wwclient:

wwclient
--------

All configured overlays are provisioned initially along with the OS image
itself; but **wwclient** periodically fetches and applies the runtime overlay to
allow configuration of some settings without a reboot.

wwclient fetches the runtime overlay every ``warewulf:update interval`` seconds
(60 by default). To apply a rebuilt runtime overlay now, reload wwclient on the
nodes, which sends it ``SIGHUP``:

.. code-block:: console

   # wwctl overlay build
   # wwctl ssh n1 systemctl reload wwclient

wwclient replaces a file when its size, mode, or modification time differs
from the overlay's copy, and a symbolic link when its target differs. Because
rebuilding an overlay gives every file in it a new modification time, wwclient
replaces every file of a rebuilt runtime overlay, even one whose contents have
not changed (see :ref:`systemd-services`).

wwclient contacts the ``ipaddr`` value from ``warewulf.conf`` by default. This
can be overridden by specifying a ``WW_IPADDR`` environment variable, which can
be set via an overlay in ``/etc/default/wwclient``.

wwclient applies the runtime overlay to ``/`` only when it is run as
``/warewulf/wwclient`` (``<wwclientdir>/wwclient``), as the ``wwclient`` systemd
service does. Run by any other name, such as ``./wwclient`` or a ``wwclient``
found on ``PATH``, it applies the overlay to ``/warewulf/wwclient-test``
instead, for testing.

.. warning::

   ``/warewulf/wwclient-test`` is not a sandbox. wwclient extracts the runtime
   overlay with the node's ``cpio``, which writes an archive member with an
   absolute path, a ``..`` component, or a symbolic link in its path outside
   ``/warewulf/wwclient-test``.
   Run wwclient, in either mode, only against a Warewulf server you trust, and
   enable :doc:`TLS </server/security>` so that wwclient verifies the server.

The default wwclient overlay contains a ``wwclient`` executable compiled for the
same architecture as the Warewulf server. Architecture-specific wwclient.aarch64
and wwclient.x86_64 overlays are available as well. This supports using wwclient
on cluster nodes with a different architecture than the Warewulf server.
``wwctl check`` reports nodes whose ``wwclient`` binary (from the last of the
node's system or runtime overlays that has one) is built for a different
architecture than the node's kernel, and suggests the matching
architecture-specific overlay.

``wwclient`` also provides ``overlay-diff`` to capture a baseline snapshot and
later compare a source directory against that baseline. This reports
deterministic file-level differences and is useful when creating or validating
overlay content:

.. code-block:: shell

   wwclient overlay-diff start --source ./node-root --state-file ./capture.json
   # make configuration changes under ./node-root
   wwclient overlay-diff stop --source ./node-root --state-file ./capture.json --no-interactive

Network interfaces
------------------

Warewulf ships with support for many different network interface configuration
systems. All of these are applied by default; but the list may be trimmed to
the desired system.

- ifcfg
- ifupdown
- NetworkManager
- wicked
- netplan

.. note::

   The ``ifupdown`` overlay was previously named ``debian.interfaces``. The old
   name is still supported for compatibility, but it is deprecated and will be
   removed in a future release.

Warewulf also configures both systemd and udev with the intended names of
configured network interfaces, typically based on a known MAC address.

- systemd.netname
- udev.netname

Neither overlay names a network device of type ``bond``: a bond usually takes
its MAC address from one of its member interfaces, so a rule for the bond would
also match that interface.

.. _dns:

Several of the network configuration overlays support netdev tags to further
customize the interface:

- **DNS[0-9]*:** one or more DNS servers
- **DNSSEARCH:** domain search path
- **MASTER:** the master for a bond interface

NetworkManager
^^^^^^^^^^^^^^

The NetworkManager overlay supports additional netdev tags for advanced
interface configuration:

- **parent_device:** the parent device of a vlan interface
- **vlan_id:** the vlan id for a vlan interface
- **downdelay, updelay, miimon, mode, xmit_hash_policy:**
  bond device settings
- **type:** a secondary interface type, typically used to specify the bond type
  (e.g., ``ethernet`` or ``infiniband``)
- **mtu:** specify the mtu for the interface
- **cloned-mac-address:** set a cloned MAC address for the interface

Basics
------

The **hostname** overlay sets the hostname based on the configured Warewulf
node name.

The **hosts** overlay configures ``/etc/hosts`` to include all Warewulf nodes.

The **issue** overlay configures a standard Warewulf status message for display
during login.

The **resolv** overlay configures ``/etc/resolv.conf`` based on the value of
"DNS" :ref:`nettags <nettags>`. (In most situations this should be unnecessary,
as the network interface configuration should handle this dynamically.)

.. code-block:: shell

   wwctl node set n1 --nettagadd="DNS1=1.1.1.1"
   wwctl node set n1 --nettagadd="DNS2=1.0.0.1"

fstab
-----

The **fstab** overlay configures ``/etc/fstab`` based on the data provided in the "fstab"
resource. It also creates entries for file systems defined by Ignition.

.. code-block:: yaml

   nodeprofiles:
     default:
       resources:
         fstab:
           - spec: warewulf:/home
             file: /home
             vfstype: nfs
           - spec: warewulf:/opt
             file: /opt
             vfstype: nfs

ssh
---

Two SSH overlays configure host keys (one set for all nodes in the cluster) and
``authorized_keys`` for the root account.

- ssh.authorized_keys
- ssh.host_keys

**ssh.host_keys** provisions only the host keys that exist in
``/etc/warewulf/keys``. ``wwctl configure ssh`` generates them for the types
listed under ``ssh: key types`` in ``warewulf.conf``. A key type with no key
file is skipped instead of being written as an empty file.

.. _Syncuser:

syncuser
--------

The **syncuser** overlay updates ``/etc/passwd`` and ``/etc/group`` at
provisioning time to include all users from both the Warewulf server and from
the image.

To function properly, ``wwctl image syncuser`` (or the ``--syncuser`` option
during ``import``, ``exec``, ``shell``, or ``build``) must also have been run on
the image to synchronize its user and group IDs with those of the server. See
:doc:`/images/syncuser` for details on both parts of the syncuser feature.

If a ``PasswordlessRoot`` tag is set to "true", the overlay will also insert a
"passwordless" root entry. This can be particularly useful for accessing a
cluster node when its network interface is not properly configured.

.. warning::

   ``PasswordlessRoot`` is not recommended for production; it should only be
   used during debugging, when normal authentication is not functional.

ignition
--------

The **ignition** overlay defines partitions and file systems on local disks.
Configuration may be provided via native disk, partition, and filesystem fields
or via an ``ignition`` resource.

.. code-block:: yaml

   ignition:
     storage:
       disks:
         - device: /dev/vda
           partitions:
             - label: scratch
               shouldExist: true
               wipePartitionEntry: true
           wipeTable: true
       filesystems:
         - device: /dev/disk/by-partlabel/scratch
           format: btrfs
           path: /scratch
           wipeFilesystem: false

If any disk/partition/filesystem configuration is provided for a node with
explicit arguments to ``wwctl <node|profile> set``, the ``ignition`` resource is
ignored.

To use ignition during Dracut (so that the root file system may be provisioned
before the image is loaded) include Ignition in the Dracut image.

.. code-block:: shell

   wwctl image exec rockylinux-9 -- /usr/bin/dracut --force --no-hostonly --add wwinit --add ignition --regenerate-all

If Ignition fails during Dracut, the node stops booting rather than continuing
with unprovisioned disks. If the ``ignition`` command is not present in the
Dracut image, the node continues to boot without running it.

debug
-----

The **debug** overlay is not intended to be used in configuration, but is
provided as an example. In particular, the provided ``tstruct.md.ww`` demonstrates
the use of most available template metadata.

.. code-block:: shell

   wwctl overlay show --render=<nodename> debug tstruct.md.ww

.. _localtime:

localtime
---------

The **localtime** overlay configures the timezone of a cluster node to match
that of the Warewulf server; alternatively, a different timezone may be
specified with a ``localtime`` tag.

.. code-block:: shell

   wwctl profile set default --tagadd="localtime=UTC"

sfdisk
------

The **sfdisk** overlay partitions block devices during wwinit. Configuration may
be provided using native disk and partition configuration or via an ``sfdisk``
resource.

Multiple devices can be partitioned, with each device provided as an item in
``sfdisk`` list.

.. code-block:: yaml

   sfdisk:
     - device: /dev/sda
       label: gpt
       partitions:
         - device: /dev/sda1
           name: sfdisk-rootfs
           size: 4194304
         - device: /dev/sda2
           name: sfdisk-scratch
           size: 1048576
         - device: /dev/sda3
           name: sfdisk-swap
           size: 2097152

All headers and named partition fields supported by the ``sfdisk`` input format
are supported in the ``sfdisk`` resource.

If any disk/partition configuration is provided for a node with explicit
arguments to ``wwctl <node|profile> set``, the ``sfdisk`` resource is ignored.

To use the sfdisk overlay, include sfdisk in the Dracut image. Optionally also
include blockdev and/or udevadm, to allow the partition table to be re-scanned.

.. code-block:: shell

   wwctl image exec rockylinux-8 -- /usr/bin/dracut --force --no-hostonly --add wwinit --install sfdisk --install blockdev --install udevadm --regenerate-all

For more information, see the :ref:`provision to disk` section.

mkfs
----

The **mkfs** overlay formats block devices during wwinit. Configuration may be
provided using native filesystem fields or via an ``mkfs`` resource.

.. code-block:: yaml

   mkfs:
     - device: /dev/sda1 # the device to format
       type: xfs # what type of file system to create
       options: -b 1024 # additional options to pass to mkfs
       overwrite: false # whether to overwrite an existing format
       size: 0 # defaults to the full device

If any filesystem configuration is provided for a node with explicit arguments
to ``wwctl <node|profile> set``, the ``mkfs`` resource is ignored.

To use the mkfs overlay, include mkfs and any necessary file-system-specific
sub-commands in the Dracut image. Optionally also include wipefs to detect
existing file systems.

.. code-block:: shell

   wwctl image exec rockylinux-9 -- /usr/bin/dracut --force --no-hostonly --add wwinit --install mkfs --install mkfs.ext4 --install wipefs --regenerate-all

For more information, see the :ref:`provision to disk` section.

mkswap
------

The **mkswap** overlay formats block devices during wwinit. Configuration may be
provided using native filesystem fields or via a ``mkswap`` resource.

.. code-block:: yaml

   mkswap:
     - device: /dev/sda2 # the device to format
       overwrite: false # whether to overwrite an existing format
       label: swap # the label to set for the swap device

If any filesystem configuration is provided for a node with explicit arguments
to ``wwctl <node|profile> set``, the ``mkswap`` resource is ignored.

To use the mkswap overlay, include mkswap in the Dracut image. Optionally also
include wipefs to detect existing file systems.

.. code-block:: shell

   wwctl image exec rockylinux-9 -- /usr/bin/dracut --force --no-hostonly --add wwinit --install mkswap --regenerate-all

For a complete walkthrough of configuring swap to free memory consumed by the
in-memory image, including which root filesystem types support swap reclamation,
see :ref:`swap-and-image-memory`.

systemd mounts
--------------

Two overlays, **systemd.mount** and **systemd.swap**, configure mounted and swap
storage based on the configuration of native file system fields. They are often
paired with the ``mkfs`` and ``mkswap`` overlays.

.. _systemd-services:

systemd services
----------------

The **systemd.service** overlay generates systemd service unit files from a
``systemd.service`` resource defined in the node or profile configuration.
Each entry in the resource map defines one service unit (``<name>.service``),
enabled in each target named by its ``WantedBy`` field (``multi-user.target``
by default). Resources can only be managed with
``wwctl node edit`` or ``wwctl profile edit``.

Resource field names use systemd's native capitalization, so the resource
definition reads like a unit file:

.. code-block:: yaml

   nodes:
     n1:
       resources:
         systemd.service:
           site-tuning:
             Type: oneshot
             After: network-online.target
             RemainAfterExit: "yes"
             ExecStart: /usr/local/sbin/site-tuning.sh
             Description: Site-specific post-boot tuning
           my-daemon:
             ExecStart: /usr/local/bin/my-daemon --config /etc/my-daemon.conf
             Description: Custom site daemon
             Restart: on-failure

The following fields are supported:

.. list-table::
   :header-rows: 1

   * - Field
     - systemd section
     - Default
   * - *(map key)*
     - *(unit filename: ``<key>.service``)*
     - required
   * - ``Description``
     - ``[Unit]``
     - ``Warewulf-managed service: <name>``
   * - ``After``
     - ``[Unit]``
     - ``network-online.target``
   * - ``Before``
     - ``[Unit]``
     - *(none)*
   * - ``Wants``
     - ``[Unit]``
     - *(none)*
   * - ``Requires``
     - ``[Unit]``
     - *(none)*
   * - ``ConditionPathExists``
     - ``[Unit]``
     - *(none)*
   * - ``Type``
     - ``[Service]``
     - *(systemd default)*
   * - ``RemainAfterExit``
     - ``[Service]``
     - *(none)*
   * - ``ExecStartPre``
     - ``[Service]``
     - *(none)*
   * - ``ExecStart``
     - ``[Service]``
     - *(none)*
   * - ``ExecStartPost``
     - ``[Service]``
     - *(none)*
   * - ``ExecStop``
     - ``[Service]``
     - *(none)*
   * - ``Restart``
     - ``[Service]``
     - *(none)*
   * - ``WantedBy``
     - ``[Install]``
     - ``multi-user.target``
   * - ``PathChanged``
     - ``[Path]``
     - *(none)*
   * - ``PathModified``
     - ``[Path]``
     - *(none)*

Fields not specified are omitted from the generated unit file, deferring to
systemd's built-in defaults. ``WantedBy`` may name several targets, separated
by spaces; the unit is enabled in each of them.

To add a custom script, first write it into the node image or a site overlay,
then reference it from the resource definition. For example:

.. code-block:: shell

   # Add the script to the node image
   wwctl image exec rockylinux-9 -- bash -c \
     'cat > /usr/local/sbin/site-tuning.sh << EOF
   #!/bin/bash
   sysctl -w vm.swappiness=10
   EOF
   chmod +x /usr/local/sbin/site-tuning.sh'

   # Define the service in the profile's resources
   wwctl profile edit default

.. code-block:: yaml

   default:
     resources:
       systemd.service:
         site-tuning:
           Type: oneshot
           ExecStart: /usr/local/sbin/site-tuning.sh

Add **systemd.service** to the system overlays of the nodes or profiles that
should run the services.

Acting on changed files
^^^^^^^^^^^^^^^^^^^^^^^

A service that sets ``PathChanged`` or ``PathModified`` runs when a file
changes, rather than at boot. For such a service, the overlay also generates a
systemd path unit (``<name>.path``) that watches the given paths and starts the
service, and it enables the path unit instead of the service. Each field takes a
path or a list of paths. See ``systemd.path(5)`` for the difference between the
two.

This is a way to act on files that Warewulf updates on running nodes. For
example, with the **chrony** overlay among the node's runtime overlays, to
restart ``chronyd`` when it updates ``/etc/chrony.conf``:

.. code-block:: yaml

   default:
     resources:
       systemd.service:
         chrony-restart:
           Type: oneshot
           ExecStart: systemctl try-restart chronyd
           PathChanged: /etc/chrony.conf

To take effect without a reboot, a watched file must be in a runtime overlay,
which :ref:`wwclient <wwclient>` applies periodically.

.. note::

   The service runs whenever wwclient replaces a watched file, which is not
   only when its contents change. wwclient replaces every file of a runtime
   overlay after the overlay is rebuilt: by ``wwctl overlay build``, or, with
   ``warewulf:autobuild overlays`` enabled (as in the default
   ``warewulf.conf``), after any change to the node registry, such as
   ``wwctl node set``. The service also runs shortly after boot, when wwclient
   first applies the runtime overlay. Its command should therefore be safe to
   run at any time, as ``systemctl try-restart`` is.

   Watch files, not directories. Each time wwclient applies the runtime
   overlay (every ``warewulf:update interval`` seconds), it sets the mode,
   owner, and modification time of every directory in it, so a path unit
   watching such a directory runs every time, whether or not anything in the
   directory changed.

mig
----

The **mig** overlay configures NVIDIA MIG (Multi-Instance GPU) settings on nodes 
with supported NVIDIA GPUs. The **mig** overlay requires the NVIDIA driver and
the ``nvidia-smi`` tool to be installed and functional on the node.

MIG configuration is based on the ``gpuMigProfiles`` tag, which specifies a 
comma-separated list of MIG profiles IDs or profile short names to configure.

For example, to configure a node with four MIG instances of profile 14 and one 
instance of profile 15 on all GPUs:

.. code-block:: shell

   wwctl node set n1 --tagadd="gpuMigProfiles=14,14,14,15"

The MIG instances can also be defined by their profile short names:

.. code-block:: shell

    wwctl node set n1 --tagadd="gpuMigProfiles=2g.20gb,2g.20gb,2g.20gb,1g.20gb"   

If different GPUs on a node require different MIG configurations, the
``gpuMigProfiles`` tag can be specified as a colon-separated list of comma-separated
lists. Commas separate profiles on a single GPU. Colons separate GPUs by index order.
A value of 0 indicates no MIG partitioning and uses the full GPU.

For example, to configure a node that has four GPUs, where:

- GPU 0 has three instances of profile 14 and one instance of profile 15
- GPU 1 has two instances of profile 9
- GPU 2 and GPU 3 have one instance of profile 0 (no partitioning):


.. code-block:: shell

   wwctl node set n1 --tagadd="gpuMigProfiles=14,14,14,15:9,9:0:0"

This can also be done using profile short names:

.. code-block:: shell

   wwctl node set n1 --tagadd="gpuMigProfiles=2g.20gb,2g.20gb,2g.20gb,1g.20gb:3g.40gb,3g.40gb:0:0"

The exact MIG configuration available depends on the specific NVIDIA GPU model
present in the node. To see the available MIG profiles for a given GPU model, run:

.. code-block:: shell

  nvidia-smi mig -lgip

Refer to `NVIDIA’s documentation <https://docs.nvidia.com/datacenter/tesla/mig-user-guide/supported-mig-profiles.html>`_ for more information on MIG profiles.

Once configured, the NVIDIA MIG instances can be mapped to Slurm GRES entries 
backed by ``/dev/nvidia-caps/capXX`` device files. 

To generate the mapping of MIG instances to ``/dev/nvidia-caps/capXX`` device files
for Slurm's ``gres.conf`` file, use the script provided by this overlay on the node:

.. code-block:: shell

  /usr/bin/sh /usr/local/sbin/mig2gres

.. _host-overlays:

Host Overlays
-------------

Most overlays configure a Warewulf node. **Host overlays** configure the
Warewulf server itself. They are applied to the server's own ``/`` rather than
into a node image.

Warewulf ships host overlays specific to the services they configure:

.. list-table::
   :header-rows: 1

   * - Overlay
     - Templates
     - Configures
   * - ``dhcpd``
     - ``etc/dhcp/dhcpd.conf.ww``
     - The ISC ``dhcpd`` service. Also installs ``/etc/dhcpd.conf`` as a
       symlink to ``/etc/dhcp/dhcpd.conf``, for distributions (such as
       openSUSE) which read the former path.
   * - ``dnsmasq``
     - ``etc/dnsmasq.d/ww4-hosts.conf.ww``,
       ``etc/dnsmasq.d/ww4-listen.conf.ww``
     - ``dnsmasq``, as an alternative to ``dhcpd``.
   * - ``hosts``
     - ``etc/hosts.ww``
     - ``/etc/hosts``, with an entry for every node network device and BMC.
       This is the one overlay that is both a host overlay and a node
       overlay: the same template renders the server's file and the nodes'.
       On the server it preserves everything above a
       ``# Do not edit after this line`` marker and regenerates the rest,
       so hand-written entries survive; on a node it generates the whole
       file, including the loopback entries.
   * - ``nfsd``
     - ``etc/exports.ww``
     - The exports of the NFS kernel server.
   * - ``ssh.wwctl``
     - ``etc/profile.d/ssh_setup.sh.ww``,
       ``etc/profile.d/ssh_setup.csh.ww``
     - Login scripts which generate a cluster ssh key for each user on their
       first login to the server.
   * - ``tftproot``
     - ``grub.cfg.ww``
     - The top-level ``grub.cfg`` in the TFTP root, which is read by nodes
       that boot via GRUB (see ``warewulf:grubboot``).

Each host overlay is applied by the ``wwctl configure`` subcommand for the
service it configures, and all of them by ``wwctl configure --all``. Applying
them can be disabled entirely with ``warewulf:host overlay`` in
``warewulf.conf``.

Which overlays each service applies is configured with an ``overlays``
setting in that service's section of ``warewulf.conf``.

.. list-table::
   :header-rows: 1

   * - Setting
     - Applied by
     - Typical value
   * - ``dhcp:overlays``
     - ``wwctl configure dhcp``
     - ``dhcpd`` (``dnsmasq`` where dnsmasq provides DHCP)
   * - ``tftp:overlays``
     - ``wwctl configure tftp``
     - ``tftproot`` (``dnsmasq,tftproot`` where dnsmasq provides TFTP)
   * - ``nfs:overlays``
     - ``wwctl configure nfs``
     - ``nfsd``
   * - ``ssh:overlays``
     - ``wwctl configure ssh``
     - ``ssh.wwctl``
   * - ``hostfile:overlays``
     - ``wwctl configure hostfile``
     - ``hosts``

These settings have no compiled-in default: the values above come from the
``warewulf.conf`` packaged for each operating system. When a service lists more
than one overlay, the overlays are applied left to right, with files from the
rightmost overlay taking precedence.

Customizing host overlays
^^^^^^^^^^^^^^^^^^^^^^^^^

There are two ways to change what a service writes to the server.

**Shadow an overlay.** A site overlay takes precedence over a distribution
overlay of the same name, so creating a site overlay named ``dhcpd`` replaces
the distribution ``dhcpd`` overlay entirely for every service that lists it.
``wwctl overlay edit`` and ``wwctl overlay import`` clone a distribution overlay
to a site overlay on first use, so editing a host overlay template shadows it
automatically. Because the site overlay replaces the whole overlay rather than
merging file by file, a shadowed overlay keeps only the files it contains
itself, and it no longer receives template updates from Warewulf packages.

**Add a site-local overlay to the list.** Leave the shipped overlay in place
and append your own overlay to that service's ``overlays`` list. The list is
applied left to right, so the rightmost overlay wins for any file that
appears in more than one:

.. code-block:: yaml

   dhcp:
     overlays: dhcpd,mysite-dhcpd

Here ``mysite-dhcpd`` can add files that ``dhcpd`` does not provide, or
override individual files from it, while still tracking packaged updates to
the rest of ``dhcpd``. Create such an overlay with ``wwctl overlay create
mysite-dhcpd``.

Existing files on the server are copied to backup files with a ``wwbackup``
suffix at the first run. (Subsequent use of a host overlay won't overwrite
existing ``wwbackup`` files.)

``wwctl`` logs a security warning when it applies a host overlay whose
``rootfs`` directory is writable by group or other.

.. note::

   These templates were previously all part of a single overlay named
   ``host``, which every service applied. Warewulf no longer ships a ``host``
   overlay, and no longer applies a site overlay of that name implicitly.

   When ``wwctl upgrade config`` finds a site ``host`` overlay still on disk, it
   appends ``host`` to each service's ``overlays``, at the end of the list
   where it keeps the precedence it used to have, so that local
   customizations continue to take effect. Move those customizations into the
   overlay for the relevant service and remove the ``host`` entries; until
   you do, each service continues to apply the whole of the old overlay.
