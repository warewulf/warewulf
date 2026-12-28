.. _server-configuration:

====================
Server Configuration
====================

By default, the Warewulf server configuration is located at
``/etc/warewulf/warewulf.conf``. This is a YAML-formatted configuration file
used to configure the Warewulf server itself and its external services.

An initial ``warewulf.conf`` is packaged with Warewulf. Each section is covered
in detail below.

Once Warewulf has been installed and configured:

* run ``wwctl configure --all`` to reconfigure external services
* run ``systemctl restart warewulfd`` to apply the configuration to the Warewulf
  server

Re-run both of these commands when making changes to ``warewulf.conf``.

.. code-block:: yaml

   ipaddr: 192.168.1.1
   netmask: 255.255.255.0
   network: 192.168.1.0
   warewulf:
     port: 9873
     secure: true
     tls: true
     tls port: 9874
     update interval: 60
     autobuild overlays: true
     host overlay: true
     grubboot: false
   dhcp:
     enabled: true
     template: default
     systemd name: dhcpd
     overlays: dhcpd
   tftp:
     enabled: true
     tftproot: /var/lib/tftpboot
     systemd name: tftp
     overlays: tftproot
     ipxe:
       00:0B: arm64-efi/snponly.efi
       "00:00": undionly.kpxe
       "00:07": ipxe-snponly-x86_64.efi
       "00:09": ipxe-snponly-x86_64.efi
   nfs:
     enabled: true
     systemd name: nfsd
     overlays: nfsd
   ssh:
     key types:
       - ed25519
       - ecdsa
       - rsa
     overlays: ssh.wwctl
   hostfile:
     overlays: hosts
   image mounts:
     - source: /etc/resolv.conf
       dest: /etc/resolv.conf
   paths:
     bindir: /usr/bin
     sysconfdir: /etc
     localstatedir: /var/lib
     cachedir: /var/cache
     ipxesource: /usr/share/ipxe
     srvdir: /var/lib
     firewallddir: /usr/lib/firewalld/services
     systemddir: /usr/lib/systemd/system
     datadir: /usr/share
     wwoverlaydir: /var/lib/warewulf/overlays
     wwchrootdir: /var/lib/warewulf/chroots
     wwprovisiondir: /var/lib/warewulf/provision
     wwclientdir: /warewulf


warewulf
========

.. code-block:: yaml

   ipaddr: 192.168.1.1
   netmask: 255.255.255.0
   network: 192.168.1.0
   warewulf:
     port: 9873
     secure: true
     tls: true
     tls port: 9874
     update interval: 60
     autobuild overlays: true
     host overlay: true
     grubboot: false

* ``ipaddr``: The Warewulf server address on the cluster network. This
  configuration must match the server's IP address.

  If ``ipaddr`` is specified as a CIDR address, ``netmask`` and ``network`` may
  be omitted.

* ``netmask``: The netmask for the cluster network.

* ``network``: The address of the cluster network itself.

* ``warewulf:port``: This is the port that the Warewulf web server will be
  listening on. It is recommended not to change this so there is no misalignment
  with node's expectations of how to contact the Warewulf service.

* ``warewulf:secure``: Selects the routes that only respond to requests
  originating from a privileged (< 1024) TCP port. This prevents non-root users
  on a node from requesting content that may contain sensitive information.
  The value may be:

  * ``true`` (the default, also used when the value is unset or null): secures
    ``runtime`` and ``files``.
  * ``false``: secures no routes.
  * ``all``: secures every route listed below, including routes added in later
    releases.
  * A list of routes:

    * ``runtime``: the runtime overlay (``/runtime/``).
    * ``system``: the system overlay (``/system/``).
    * ``files``: the ``/files/`` route.

  .. code-block:: yaml

     warewulf:
       secure:
         - runtime
         - system

  .. list-table::
     :header-rows: 1

     * - Value
       - Runtime overlay
       - System overlay
       - ``/files/``
     * - ``false``, or ``[]``
       - any port
       - any port
       - any port
     * - ``true`` (default when unset)
       - privileged
       - any port
       - privileged
     * - ``all``
       - privileged
       - privileged
       - privileged
     * - a list
       - privileged if listed
       - privileged if listed
       - privileged if listed

  Securing ``system`` requires the two-stage dracut boot (see
  :ref:`booting with dracut`). iPXE and GRUB cannot fetch the system overlay
  from a privileged port, so single-stage boots fail when ``system`` is
  secured. ``wwctl check`` reports nodes that do not boot two-stage.

  When ``runtime`` is secured, ``wwclient`` uses TCP port 987 by default. (A
  different port can be specified at ``wwclient:port``.)

  Changing this option requires rebuilding node overlays and rebooting compute
  nodes to configure them to use a privileged port for ``wwclient``.

  ``wwclient`` from earlier releases cannot read ``all`` or a list. Rebuild or
  delete any site-cloned ``wwclient`` overlay before using these forms.

* ``warewulf:secure files``: Deprecated. Include or omit ``files`` in
  ``warewulf:secure`` instead. When set, it overrides whether ``files`` is
  secured. ``wwctl upgrade config`` folds it into ``warewulf:secure``. If
  folding changes which routes are secured, ``warewulf:secure`` becomes a list.
  For example, ``all`` with ``secure files: false`` becomes ``[runtime,
  system]``, which does not include routes added in later releases.

* ``warewulf:tls``: Whether ``warewulfd`` serves HTTPS on ``tls port`` and
  ``wwclient`` fetches the runtime overlay over it, verifying the server's
  certificate. Defaults to ``true`` from Warewulf v4.8.0, and to ``false``
  before. When TLS is enabled, ``warewulfd`` creates a key and self-signed
  certificate in ``/etc/warewulf/tls/`` if none exist. When it is disabled,
  ``warewulfd``, ``wwctl configure``, and ``wwctl check`` warn. See
  :doc:`security`.

* ``warewulf:tls port``: The port for HTTPS. Defaults to ``9874``.

* ``warewulf:update interval``: This defines the frequency (in seconds) with
  which the Warewulf client on the compute node fetches overlay updates.

* ``warewulf:autobuild overlays``: Controls whether per-node overlays will
  automatically be rebuilt. (e.g., when an underlying overlay is changed)

  Overlay autobuild is not 100% reliable; but it is particularly useful for
  building overlays for new nodes.

* ``warewulf:host overlay``: Controls whether the host overlays are applied to
  the Warewulf server during configuration. (Host overlays are used to
  configure external services on the server. See :ref:`host-overlays`.)

* ``warewulf:image compression``: Set to ``zstd`` to build a zstd copy of each
  image in addition to the gzip copy, and have nodes use it. The server needs
  ``zstd``, the image kernel needs zstd initramfs support, and two-stage boot
  needs ``zstd`` and an up-to-date ``warewulf-dracut`` in the image (without
  them it keeps using gzip). Run ``wwctl image build --all`` after changing it.
  iPXE cannot decompress zstd, so with the ``imgextract`` method the kernel
  decompresses the image instead. GRUB boot and overlays still use gzip.

* ``warewulf:grubboot``: Controls whether iPXE (default) or GRUB is used as the
  bootloader for PXE boot. UEFI HTTP boot ignores this setting and follows
  ``warewulf:http boot`` instead. (See :ref:`HTTP boot`.)

* ``warewulf:http boot``: Chooses what UEFI HTTP boot clients start: the
  shim/GRUB chain (``grub``, the default) or an iPXE binary served over HTTP
  (``ipxe``). It only affects clients that boot via UEFI HTTP boot; clients
  that boot via TFTP follow ``warewulf:grubboot``. With ``ipxe``, only x86-64
  (architecture type 16) and arm64 (architecture type 19) HTTP boot clients
  receive an iPXE URL; HTTP boot clients of other architectures get no boot
  file.

dhcp
====

The DHCP external service can be configured explicitly with ``wwctl configure
dhcp``. This (re)writes the DHCP configuration and enables and (re)starts the
DHCP service.

.. code-block:: yaml

   dhcp:
     enabled: true
     template: default
     systemd name: dhcpd
     overlays: dhcpd

* ``dhcp:enabled``: Whether Warewulf should configure a DHCP server on the
  cluster network. Set to ``false`` when managing DHCP separately.

* ``dhcp:template`` An optional DHCP template variable to control the
  generation of the DHCP template.
  
  Specifying ``template: static`` populates ``dhcpd.conf`` with static leases
  for each host, bypassing the DHCP range. (Run ``wwctl configure dhcp`` to
  update ``dhcpd.conf`` when nodes are added, removed, or changed.)

* ``dhcp:range start`` and ``dhcp:range end``: Defines a dynamic DHCP range to
  use when provisioning cluster nodes. This address range must exist in the
  cluster network defined above. (Otherwise, the DHCP server will fail to
  start).

  This range should not overlap with IP addresses assigned to nodes in
  ``nodes.conf``.

* ``dhcp:systemd name``: Identifies the systemd service that manages the DHCP
  service. Used during ``wwctl configure dhcp`` to restart the service.

* ``dhcp:overlays``: A comma-separated list of host overlays to apply during
  ``wwctl configure dhcp``. Typically ``dhcpd``, or ``dnsmasq`` where dnsmasq
  provides DHCP. See :ref:`host-overlays`.

* ``dhcp:ra``: Where IPv6 Router Advertisements (RAs) come
  from on the provisioning network. This setting only affects the dnsmasq
  backend; the ISC ``dhcpd`` server does not send Router Advertisements. One
  of:

  - ``warewulf`` (default): dnsmasq sends RAs (``enable-ra``) and acts as the
    default router for the provisioning network.

  - ``warewulf-no-default-route``: dnsmasq still sends RAs, but with a router
    lifetime of 0 (``ra-param=*,0,0``), so clients do not use the Warewulf
    server as their default gateway. Use this when an upstream router already
    provides RAs and default routing, but Warewulf should still set the M or O
    flag that iPXE needs before it starts DHCPv6.

  - ``upstream``: Warewulf sends no Router Advertisements; the upstream router
    must provide them. iPXE only starts DHCPv6 when the RA it receives has the
    M (managed) or O (other configuration) flag set: the upstream router's RAs
    must set M when DHCPv6 assigns addresses (stateful DHCPv6: ``range6
    start``/``range6 end`` are configured, or ``dhcp:template`` is ``static``
    and nodes have IPv6 addresses), or O otherwise (stateless DHCPv6), or iPXE
    never requests DHCPv6 and boot fails with ``Nothing to boot: No such file
    or directory``.

  An unknown value is treated as ``warewulf``, and ``wwctl check`` reports it
  as an error.

tftp
====

The TFTP external service can be configured explicitly with ``wwctl configure
tftp``. This writes the appropriate bootloader executables to the TFTP root
directory and enables the TFTP service.

.. code-block:: yaml

   tftp:
     enabled: true
     tftproot: /var/lib/tftpboot
     systemd name: tftp
     overlays: tftproot
     ipxe:
       00:0B: arm64-efi/snponly.efi
       "00:00": undionly.kpxe
       "00:07": ipxe-snponly-x86_64.efi
       "00:09": ipxe-snponly-x86_64.efi

* ``tftp:enabled``: Whether Warewulf should configure a TFTP server on the
  cluster network. Set to ``false`` when managing TFTP separately.

* ``tftp:tftproot``: Identifies the local path being served by the managed TFTP
  server. Warewulf creates a ``warewulf/`` subdirectory and copies iPXE and/or
  GRUB bootloader files to this location depending on the server configuration.

* ``systemd name``: Identifies the systemd service that manages the TFTP
  service. Used during ``wwctl configure tftp`` to restart the service.

* ``tftp:overlays``: A comma-separated list of host overlays to apply during
  ``wwctl configure tftp``. Typically ``tftproot``. See :ref:`host-overlays`.

* ``ipxe``: A map of DHCP option architecture-types to the iPXE binary that
  should be used for that architecture. iPXE binaries are searched for in
  ``paths:ipxesource``. By default, these paths correspond to the location of
  the correct iPXE binary for each architecture in the distribution iPXE
  packages; but they can be specified explicitly when providing a local iPXE
  build.

nfs
===

The NFS external service can be configured explicitly with ``wwctl configure
nfs``. This configures the NFS server (particularly ``/etc/exports``) on the
Warewulf server and enables and starts the NFS service.

.. code-block:: yaml

   nfs:
     enabled: true
     export paths:
       - path: /home
         export options: rw,sync
       - path: /opt
         export options: ro,sync,no_root_squash
     systemd name: nfsd
     overlays: nfsd

* ``nfs:enabled``: Whether Warewulf should configure an NFS server on the
  cluster network. Set to ``false`` when not required or when managing NFS
  separately.

* ``nfs:export paths``: A list of NFS exports to configure on the Warewulf
  server. Each export defines a ``path`` to be exported and the ``export
  options`` for that export.

* ``systemd name``: Identifies the systemd service that manages the NFS
  service. Used during ``wwctl configure nfs`` to restart the service.

* ``nfs:overlays``: A comma-separated list of host overlays to apply during
  ``wwctl configure nfs``. Typically ``nfsd``. See :ref:`host-overlays`.

ssh
===

*New in Warewulf v4.5.1*

SSH key types to generate during ``wwctl configure ssh``. This creates the
appropriate host keys (stored in ``/etc/warewulf/keys/``) and authentication
keys for passwordless ``ssh`` to cluster nodes. It also installs shell profiles
``/etc/profile.d/ssh_setup.csh`` and ``/etc/profile.d/ssh_setup.sh`` to
initialize authentication keys for new users if and when they log into the
Warewulf server.

.. code-block:: yaml

   ssh:
     key types:
       - ed25519
       - ecdsa
       - rsa
     overlays: ssh.wwctl

* ``ssh:key types``: Warewulf generates host keys for each listed key type.

The first listed key type is used to generate authentication ssh keys.

* ``ssh:overlays``: A comma-separated list of host overlays to apply during
  ``wwctl configure ssh``. Typically ``ssh.wwctl``. See :ref:`host-overlays`.

hostfile
========

``wwctl configure hostfile`` updates the Warewulf server's ``/etc/hosts`` file
to include expected configuration for the server itself as well as the known
names of the cluster nodes and their interfaces.

.. code-block:: yaml

   hostfile:
     overlays: hosts

* ``hostfile:overlays``: A comma-separated list of host overlays to apply
  during ``wwctl configure hostfile``. Typically ``hosts``. See
  :ref:`host-overlays`.

image mounts
============

A list of paths to temporarily mount from the Warewulf server into an image
during ``wwctl image exec`` and ``wwctl image shell``, typically to allow them
to operate in the host environment prior to deployment.

.. code-block:: yaml

   image mounts:
     - source: /etc/resolv.conf
       dest: /etc/resolv.conf

* ``image mounts:source``: The path on the Warewulf server to mount into the
  image.

* ``image mounts:dest``: The path in the image to use for the mount.

* ``image mounts:readonly``: Whether the mount should be read-only (``true``)
  or allow writes into the server path (``false``).

* ``image mounts:copy``: When ``true``, copy files into the image rather than
  mount. This is useful for initializing files with a starting value from the
  Warewulf server that should then be maintained as part of the image.

paths
=====

*New in Warewulf v4.5.0*

Override paths to images, overlays, and other Warewulf components.

.. code-block:: yaml

   paths:
     sysconfdir: /etc
     cachedir: /var/cache
     ipxesource: /usr/share/ipxe
     datadir: /usr/share
     wwoverlaydir: /var/lib/warewulf/overlays
     wwchrootdir: /var/lib/warewulf/chroots
     wwprovisiondir: /var/lib/warewulf/provision
     wwclientdir: /warewulf

* ``paths:sysconfdir``: The parent directory for the ``warewulf`` configuration
  directory, which stores ``warewulf.conf`` and ``nodes.conf``.

* ``paths:cachedir``: The parent directory for the ``warewulf`` cache of OCI
  images during ``wwctl image import``. The cache is stored at
  ``$cachedir/warewulf`` and can be cleared with ``wwctl clean``.

* ``paths:ipxesource``: Where to get iPXE binaries. These files are copied to
  ``warewulf.conf:tftp:tftproot`` by ``wwctl configure tftp``.

* ``datadir``: Parent directory for distribution overlays and BMC templates.

* ``paths:wwoverlaydir``: Parent directory for site overlays.

* ``paths:wwchrootdir``: Parent directory for Warewulf images.

* ``paths:wwprovisiondir``: The destination for built images and overlay images.

* ``paths:wwclientdir``: Where ``wwclient`` looks for its configuration on a
  provisioned node.

wwclient
========

Configuration for the ``wwclient`` service on cluster nodes.

.. code-block:: yaml

   wwclient:
     port: 987

* ``wwclient:port``: The source port used by ``wwclient``. Defaults to 987 when
  ``warewulf:secure`` includes ``runtime`` (a privileged port is required),
  otherwise an ephemeral port. Specify a different port if 987 is in use.

.. _server-configuration-api:

api
===

*New in Warewulf v4.6.1* 

Configuration for the REST API of the ``warewulfd`` service.

.. code-block:: yaml

   api:
     enabled: true
     tls: false
     allowed subnets:
       - 127.0.0.0/8
       - ::1/128

* ``api:enabled``: Whether the ``warewulfd`` service should provide access via a
  REST interface. Defaults to ``false``.
* ``api:tls``: Whether the REST API requires HTTPS. Defaults to ``false``. Also
  requires ``warewulf:tls``.
* ``api:allowed subnets``: Which subnets are allowed to access the REST API. By
  default, only localhost has access. Does not apply to ``/api/docs``.

See :ref:`rest-api` for authentication and the available endpoints.

logging
=======

You can control the logging verbosity using the ``WAREWULFD_LOGLEVEL``
environment variable.

The best place to set this is in ``/etc/default/warewulfd``, which is
sourced by the ``warewulfd.service`` systemd unit via the EnvironmentFile
directive.

By default, the log level is ``wwlog.INFO`` (20), and the messages are logged at
either ``INFO`` or ``SERV`` (25).

Setting the log level to ``WARN`` (30) should suppress ``INFO`` and ``SERV``
while still surfacing more important issues.

To do that, execute the following commands:

.. code-block:: console

  echo WAREWULFD_LOGLEVEL=30 >> /etc/default/warewulfd
  systemctl restart warewulfd.service
