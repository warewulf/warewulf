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
  on the Warewulf server (e.g., via ``wwctl node set --assetkey "..."``), the
  Warewulf server will only respond to requests with a matching asset tag.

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

* TLS (transport layer security) can be enabled for the Warewulf server. When
  enabled, HTTPS is used when transferring runtime overlays. The kernel and
  system image are *always* transferred unencrypted.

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

TLS can be enabled by setting ``tls: true`` in the Warewulf server
configuration.

.. code-block:: yaml

   warewulf:
     tls: true
     tls port: 9874

This enables an HTTPS server on the TLS port (default: ``9874``). A key and
self-signed certificate can be created with ``wwctl configure tls``.

By default, the key and certificate are stored in ``/etc/warewulf/tls/``.

You can also import your own keys with ``wwctl configure tls --import``.

The ``warewulf`` ``firewalld`` service opens port ``9874`` as well as ``9873``.
If you set a different ``tls port``, or use ``nftables`` directly, permit that
port yourself.

If HTTPS is enabled the delivery of the runtime overlay is disabled over HTTP,
and the runtime overlay is only retrieved by ``wwclient``.

To additionally require TLS for access to the REST API, set ``tls: true`` under
the ``api:`` section:

.. code-block:: yaml

   api:
     enabled: true
     tls: true

When ``api: tls`` is set, the REST API rejects plain-HTTP requests.
