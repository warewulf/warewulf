========
Security
========

While certain parallelization and high performance library capabilities still
require lowering the security threshold within a cluster, Warewulf strives to
support good security practices within the cluster wherever possible.

Reporting Security Vulnerabilities
==================================

Report security vulnerabilities in Warewulf privately, through `GitHub
<https://github.com/warewulf/warewulf/security/advisories/new>`_, not in a
public issue. Security fixes are made for the latest minor release series. The
`security policy <https://github.com/warewulf/warewulf/blob/main/SECURITY.md>`_
describes how reports are handled.

Provisioning Security
=====================

Provisioning is, by default, a relatively "insecure" process: there is generally
nothing preventing a user on a cluster node from spoofing a provision request
and downloading the OS image and overlays for inspection. If any of these
include secrets (e.g., private keys) they are at risk of exposure.

Without TLS, nodes cannot tell whether a response came from the Warewulf server.
Anything that can answer a node's requests on the provisioning network, such as
a host that spoofs the server's address, can supply the kernel, image, and
overlays the node boots. After boot, ``wwclient`` periodically fetches the
runtime overlay and writes it into the node's root file system as root.

There are multiple ways to secure the Warewulf provisioning process:

* The best way to secure the provisioning process is to dedicate a vLAN
  specifically for provisioning, and then not make that vLAN available in the
  provisioned environment. Warewulf can be used in such an environment (without
  ``wwclient``) but you must consult your switch documentation and features to
  implement a default vLAN for provisioning and to ensure that the runtime
  operating system is configured for a different tagged vLAN once booted.

* Warewulf can leverage hardware "asset tags" which almost all vendors support.
  This is a configurable firmware string that is accessible only via root or
  physical access. During provisioning (as well as post provisioning via
  ``wwclient``) Warewulf sends the detected asset tag to the Warewulf server as
  a "shared secret" token. If the node is also configured with an ``asset key``
  on the Warewulf server (e.g., via ``wwctl node set --asset "..."``), the
  Warewulf server will only respond to requests with a matching asset tag. A
  discoverable node with an asset key can only be discovered by a request with
  a matching asset tag. EFI boot files (``/efiboot/``) are served without an
  asset key, because firmware cannot send one.

* Warewulf can use a node's Trusted Platform Module (TPM) to release the
  runtime overlay only to the enrolled machine, and only after it proves it
  booted the kernel and images the server sent. This requires TLS and GRUB
  boot. It is in addition to the asset key, which is still checked. See
  :ref:`TPM <tpm>` for more information.

* ``warewulf:secure`` selects which of the runtime overlay, the system overlay,
  and the ``/files/`` route accept requests only from a privileged (< 1024) TCP
  port. The default, ``true``, secures the runtime overlay and ``/files/``.
  This prevents unprivileged cluster users from retrieving them. Securing the
  system overlay requires the two-stage dracut boot. See
  :ref:`server-routes-security`.

* When the nodes are booted via ``shim`` and ``grub`` Secure Boot can be enabled.
  This means that the nodes only boot the kernel which is provided by the
  distributor and also custom complied modules can't be loaded.

* TLS (transport layer security) is enabled by default from Warewulf v4.8.0,
  and can be enabled on v4.7.0 and later. When enabled, ``wwclient`` fetches
  the runtime overlay over HTTPS and verifies the server's certificate before
  applying any overlays. The kernel, image, and system overlay are *always*
  transferred over plain HTTP. See `TLS / HTTPS`_.

SELinux
=======

The Warewulf server can be run with SELinux enabled in "targeted" and
"enforcing" mode.

For more information about running SELinux-enabled cluster OS images, see
:ref:`SELinux-Enabled Images <selinux_images>`.

firewalld
=========

If the Warewulf server is running ``firewalld``, the following services must be
added for them to function:

.. code-block:: console

   firewall-cmd --permanent --add-service=warewulf
   firewall-cmd --permanent --add-service=dhcp
   firewall-cmd --permanent --add-service=nfs
   firewall-cmd --permanent --add-service=tftp
   firewall-cmd --reload

.. note::

   The DHCP, TFTP, and NFS services may be managed manually, apart from the
   Warewulf server. In that case, they may be omitted from the ``firewalld``
   configuration on the Warewulf server; but they must be accessible from where
   they are served.

nftables
========

If the Warewulf server is running ``nftables`` directly, without ``firewalld``,
ensure that TCP port ``9873`` must be permitted for cluster nodes to communicate
with the Warewulf server.

.. code-block:: console

   nft add rule inet filter input tcp dport 9873 accept
   nft list ruleset >/etc/nftables.conf
   systemctl restart nftables

TLS / HTTPS
===========

From Warewulf v4.8.0, TLS is enabled unless ``tls: false`` is set in the
Warewulf server configuration. On v4.7.x, enable it by setting ``tls: true``.

.. code-block:: yaml

   warewulf:
     tls: true
     tls port: 9874

This enables an HTTPS server on the TLS port (default: ``9874``). If no key and
certificate exist, ``warewulfd`` creates a key and self-signed certificate when
it starts (from v4.8.0), as does ``wwctl configure tls``. If only one of the two
files exists, neither replaces it: they report the missing file and stop, and
``wwctl configure tls --force`` regenerates both. Nodes receive the certificate
in the system overlay, so rebuild overlays with ``wwctl overlay build`` after
creating or importing keys, and reboot nodes to pick it up.

Disabling TLS (``tls: false``) leaves nodes unable to verify the server.
``warewulfd``, ``wwctl configure``, and ``wwctl check`` warn when TLS is
disabled.

By default, the key and certificate are stored in ``/etc/warewulf/tls/``.

You can also import your own keys with ``wwctl configure tls --import``.

The ``warewulf`` ``firewalld`` service opens port ``9874`` as well as ``9873``.
If you set a different ``tls port``, or use ``nftables`` directly, permit that
port yourself.

If HTTPS is enabled the delivery of the runtime overlay is disabled over HTTP,
and the runtime overlay is only retrieved by ``wwclient``.

``wwclient`` verifies the server against the certificate in
``/warewulf/tls/warewulf.crt``, which the ``wwinit`` overlay places in the
system overlay. Because the system overlay is itself fetched over plain HTTP
during boot, TLS protects runtime overlay updates on a node that booted from the
genuine server, but it does not protect the boot itself. To protect both:

* Enable TLS, so that a running node accepts runtime overlays only from the
  Warewulf server.
* Provision on a network that nodes cannot reach once booted, or that untrusted
  hosts cannot reach at all, so that no one can answer boot requests in the
  server's place.
* Use :ref:`TPM <tpm>` attestation, which releases the runtime overlay only to a
  node that proves it booted the kernel and images the server sent.

To additionally require TLS for access to the REST API, set ``tls: true`` under
the ``api:`` section:

.. code-block:: yaml

   api:
     enabled: true
     tls: true

When ``api: tls`` is set, the REST API rejects plain-HTTP requests.
