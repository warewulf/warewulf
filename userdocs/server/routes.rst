.. _server-routes:

=============
Server Routes
=============

The Warewulf provisioning daemon, ``warewulfd``, serves all boot and provisioning
resources over HTTP. Each resource type has a dedicated route, and nodes are
identified by their Warewulf ID (``wwid``).

``{wwid}`` is typically the node's default MAC address: a colon-separated
hexadecimal string, e.g., ``aa:bb:cc:dd:ee:ff``. Any notation that Go's
``net.ParseMAC`` accepts is also accepted, including dashes
(``aa-bb-cc-dd-ee-ff``), dotted groups (``aabb.ccdd.eeff``), upper case, and
EUI-64 and InfiniBand addresses. ``warewulfd`` normalizes the ``wwid`` to
lower-case, colon-separated form before looking up the node, and matches it
against node hardware addresses normalized the same way. A ``wwid`` that is not
a hardware address is rejected with ``400 Bad Request``.

.. note::

   The port ``warewulfd`` listens on is configured with ``warewulf:port`` in
   ``warewulf.conf`` (default: ``9873``). When TLS is enabled, a second listener
   is started on the port configured with ``warewulf:tls port`` (default: ``9874``).

URL Patterns
============

Every provisioning route (except ``/status``) supports
six equivalent URL patterns for specifying the node identity:

.. code-block:: none

   /{stage}/{wwid}           # wwid in path
   /{stage}?wwid={wwid}      # wwid as query parameter
   /{stage}                  # wwid resolved from ARP cache

   /provision/{wwid}?stage={stage}
   /provision?wwid={wwid}&stage={stage}
   /provision?stage={stage}  # wwid resolved from ARP cache

The ``/efiboot/`` route is an exception: the path segment contains the boot
file name rather than a wwid, and the node is identified via ``?wwid=`` or ARP:

.. code-block:: none

   /efiboot/{file}                    # file in path, wwid from ARP
   /efiboot/{file}?wwid={wwid}        # file in path, explicit wwid
   /efiboot?wwid={wwid}&file={file}   # both as query parameters

Common Query Parameters
=======================

Most provisioning routes accept the following query parameters:

* ``wwid``: Warewulf ID of the node, typically its default MAC address. Used
  when the node identity is not embedded in the URL path. Takes priority over
  ARP lookup; the path always takes priority over the ``wwid`` query parameter.

* ``assetkey``: Hardware asset tag. If the node has an ``AssetKey`` configured
  in ``nodes.conf``, the server requires this parameter to match before serving
  content other than EFI boot files, and before discovering the node. See
  :ref:`Security <server-routes-security>` below.

* ``uuid``: System UUID of the requesting node. Accepted for logging purposes.

* ``compress``: Compression format for the response. The only supported value
  is ``gz``. When ``compress=gz`` is specified, the server serves a pre-built
  gzip-compressed version of the file. If no compressed version exists, the
  server returns ``404 Not Found``. Any other value returns ``400 Bad
  Request``.

Provisioning Routes
===================

``/ipxe/{wwid}``
----------------

Serves a rendered iPXE boot script for the node identified by ``{wwid}``.

The script is rendered as a Go template from a file in
``/etc/warewulf/ipxe/``. The specific template used is determined by the
node's ``Ipxe`` field (defaulting to ``default``); for example, a node with
``Ipxe: dracut`` receives the template from
``/etc/warewulf/ipxe/dracut.ipxe``.

If the requesting node is not known to Warewulf, the server falls back to
serving ``/etc/warewulf/ipxe/unconfigured.ipxe``.

**Query parameters:** ``assetkey``, ``uuid``

``/kernel/{wwid}``
------------------

Serves the raw kernel binary for the node identified by ``{wwid}``. The
kernel is taken from the node's assigned image.

**Query parameters:** ``assetkey``, ``uuid``, ``compress``

``/image/{wwid}``
-----------------

Serves the raw OS image file for the node identified by ``{wwid}``.

**Query parameters:** ``assetkey``, ``uuid``, ``compress``

``/initramfs/{wwid}``
---------------------

Serves the initramfs binary for the node identified by ``{wwid}``. The
initramfs is extracted from the node's assigned image based on the node's
kernel version. This route is used in two-stage boot configurations. See
:ref:`booting with dracut` for details.

**Query parameters:** ``assetkey``, ``uuid``, ``compress``

``/system/{wwid}``
------------------

Serves the system overlay image for the node identified by ``{wwid}``.
The system overlay is rendered at provisioning time and contains
configuration files that are static for the lifetime of the boot.

When ``autobuild overlays`` is enabled in ``warewulf.conf``, the server
will automatically rebuild the overlay if it is out of date relative to
``nodes.conf`` or the overlay source files.

When ``warewulf:secure`` includes ``system`` (or is ``all``), this route
requires that the request originate from a privileged TCP port (port number
less than 1024); otherwise the server returns ``403 Forbidden``. Only the
two-stage dracut boot can meet this requirement. See
:ref:`Security <server-routes-security>` below.

**Query parameters:** ``assetkey``, ``uuid``, ``compress``

``/runtime/{wwid}``
-------------------

Serves the runtime overlay image for the node identified by ``{wwid}``.
The runtime overlay is rendered on demand and may contain node-specific
secrets. ``wwclient`` fetches the runtime overlay periodically during normal
operation.

When ``warewulf:secure`` includes ``runtime`` (the default), this route
requires that the request originate from a privileged TCP port (port number
less than 1024); otherwise the server returns ``403 Forbidden``. This prevents
unprivileged users on a node from retrieving the runtime overlay.

When TLS is enabled in ``warewulf.conf``, this route requires that the request
arrive over HTTPS. Plain-HTTP requests are rejected with ``403 Forbidden``. The
HTTPS listener port is configured with ``warewulf:tls port``.

For a node with TPM attestation enabled, the request must carry the node's
runtime secret in the ``X-Warewulf-TPM-Secret`` header. Without a valid secret,
the server responds ``401 Unauthorized`` with ``X-Warewulf-TPM: required``,
which tells ``wwclient`` to attest through ``/tpm/nonce`` and ``/tpm/quote``.
Without TLS, such a node's runtime overlay is refused with ``403 Forbidden``.

**Query parameters:** ``assetkey``, ``uuid``, ``compress``

``/tpm/nonce/{wwid}``
---------------------

Issues a random, single-use nonce for a TPM quote by the node identified by
``{wwid}``. The nonce expires after 60 seconds. Only ``POST`` is accepted. See
:ref:`TPM <tpm>`.

This route, ``/tpm/quote/{wwid}`` and ``/tpm/confirm/{wwid}`` require HTTPS, a node with TPM
attestation enabled (``--tpm=true``), the node's asset key if one is set, and,
when ``warewulf:secure`` is enabled, a privileged source port.

**Query parameters:** ``wwid`` (instead of ``{wwid}``), ``assetkey``, ``uuid``

``/tpm/quote/{wwid}``
---------------------

Accepts a node's TPM attestation evidence (a quote over a nonce from
``/tpm/nonce``, its event log, and its endorsement and attestation keys) as
JSON in a ``POST`` body. The server verifies that the quote is fresh and from
a genuine TPM key, that the event log reproduces it, that every file GRUB
measured was sent by this server, and that the TPM and its firmware baseline
match the node's enrollment. If so, it responds with a credential that only the
node's TPM can decrypt; the secret inside unlocks the node's runtime overlay.
For a node that isn't enrolled yet, using that secret also completes its
enrollment.

If the TPM or its baseline differs from the enrollment, the response is ``409``
with the reason and a credential, for example
``{"error": "baseline_changed", "credential": {...}}``. Nothing is recorded until
the node proves it holds the TPM by presenting the decrypted secret at
``/tpm/confirm/{wwid}``. Other rejections return ``400`` or ``403`` with a JSON
body naming the reason, for example ``{"error": "boot_files_unknown"}``. See
:ref:`TPM <tpm>` for the reasons.

**Query parameters:** ``wwid`` (instead of ``{wwid}``), ``assetkey``, ``uuid``

``/tpm/confirm/{wwid}``
-----------------------

Records a TPM change reported by a ``409`` from ``/tpm/quote`` as a candidate
for an administrator to approve. The node sends the secret it decrypted from
that response's credential in the ``X-Warewulf-TPM-Secret`` header, proving
the attestation key that quoted the change is in the TPM holding the claimed
endorsement key. Responds ``200 {"candidate": "<ID>"}``, or ``401`` if the
secret doesn't match. Only ``POST`` is accepted.

**Query parameters:** ``wwid`` (instead of ``{wwid}``), ``assetkey``, ``uuid``

``/efiboot/{file}``
-------------------

Serves EFI boot files for GRUB-based booting. The requesting node is
identified by ``?wwid=`` (preferred) or, if not supplied, by an ARP lookup
of the client's IP address against the kernel's ARP cache (``/proc/net/arp``).
This route is intended for EFI HTTP Boot clients, where the firmware fetches
a boot URI from DHCP and cannot perform variable substitution.

.. note::

   On large clusters the kernel's default ARP cache limits may be exceeded,
   causing node identification to fail. See
   :ref:`arp-cache-overflow-on-large-clusters` for tuning guidance.

The ``{file}`` component determines what is served:

* ``shim.efi``: Serves the ``shim.efi`` binary extracted from the node's
  assigned image.
* ``grub.efi`` (or ``grubx64.efi``, ``grubaa64.efi``, ``grubia32.efi``,
  ``grubarm.efi``, ``grub-tpm.efi``): Serves the GRUB EFI binary extracted
  from the node's assigned image.
* ``grub.cfg``: Serves a rendered GRUB configuration file from
  ``/etc/warewulf/grub/grub.cfg.ww``. The configuration is rendered as a Go
  template for the identified node.
* The paths of the configured iPXE binaries (``warewulf.conf``'s
  ``tftp.ipxe`` values, matched in full, e.g.
  ``/efiboot/arm64-efi/snponly.efi``): Serves the iPXE binary from the iPXE
  source directory (``paths.ipxesource``). Unlike the files above, iPXE
  binaries are the same for every node and are served without node
  identification, and an anonymous download is not recorded in the node
  status. Only binaries configured with relative paths are served; values
  given as absolute paths are available over TFTP only. Binaries are read
  directly from ``paths.ipxesource``, not from the TFTP copies, so each must
  be a regular file there or a symlink that resolves within that directory.

``/efiboot/`` file requests do not require an asset key.

Because ``shim.efi`` resolves subsequent files relative to its own load URL,
GRUB and ``grub.cfg`` are also fetched from the ``/efiboot/`` path. The
``grub.cfg`` served by this route uses ``${net_default_mac}`` to embed the
node's wwid in all further provisioning URLs, directing subsequent requests
to the per-node ``/grub/{wwid}`` route.

**Query parameters:** ``uuid``, ``wwid``, ``file``

* ``file``: The EFI file to serve (``shim.efi``, a GRUB binary, ``grub.cfg``,
  or a configured iPXE binary path). Used when the file name is not embedded
  in the URL path.

.. note::

   ``/efiboot/`` is the recommended route for EFI HTTP Boot clients. For
   TFTP-booted GRUB clients that know their own wwid, use
   ``/grub/{wwid}`` to fetch the per-node GRUB configuration directly.

``/grub/{wwid}``
----------------

Serves a rendered GRUB configuration file for the node identified by
``{wwid}``. The configuration is rendered from
``/etc/warewulf/grub/grub.cfg.ww`` as a Go template. This route is the
preferred method for TFTP-booted GRUB clients to fetch their per-node
configuration, as the node identity is explicit in the URL rather than
resolved via ARP.

**Query parameters:** ``assetkey``, ``uuid``, ``wwid``

``/provision/{wwid}``
---------------------

.. deprecated::

   This route is maintained for backwards compatibility. New configurations
   should use the dedicated routes described above.

A legacy dispatcher route. The provisioning stage is determined by the
``stage`` query parameter, which is dispatched to the appropriate handler:

* ``stage=ipxe`` → ``/ipxe/``
* ``stage=kernel`` → ``/kernel/``
* ``stage=image`` → ``/image/``
* ``stage=initramfs`` → ``/initramfs/``
* ``stage=system`` → ``/system/``
* ``stage=runtime`` → ``/runtime/``
* ``stage=grub`` → ``/grub/``

**Query parameters:** ``stage`` (required), ``assetkey``, ``uuid``, ``compress``

Status Route
============

``/status``
-----------

Returns a JSON object containing the last-known provisioning status for all
nodes that have contacted the server. No authentication is required.

.. code-block:: none

   {
     "nodes": {
       "node01": {
         "node name": "node01",
         "stage": "RUNTIME_OVERLAY",
         "sent": "2 kB",
         "ipaddr": "10.0.1.1",
         "last seen": 1712345678
       }
     }
   }

The ``stage`` field reflects the most recent provisioning stage completed for
the node. Possible values include ``IPXE``, ``KERNEL``, ``IMAGE``,
``INITRAMFS``, ``SYSTEM_OVERLAY``, ``RUNTIME_OVERLAY``, and ``EFI``.

REST API
========

When enabled in ``warewulf.conf``, ``warewulfd`` exposes a REST API under
``/api/``. The API provides programmatic access to nodes, profiles, images,
and overlays. Interactive documentation is available at ``/api/docs``.

When TLS is enabled, access to the REST API can additionally be restricted to
HTTPS-only requests by setting ``api: tls: true`` in ``warewulf.conf``.

See :ref:`rest-api` for full details.

Files Route
===========

``/files/{path}``
-----------------

Serves static files from the warewulf files directory (``wwfilesdir`` in
``warewulf.conf``, defaulting to ``/var/lib/warewulf/files``). Subdirectories
are supported.

Every request must identify a node, either via the ``?wwid=`` query parameter
(a hardware address) or by ARP cache lookup of the requesting IP. If no node
can be identified, the server returns ``401 Unauthorized``.

When ``warewulf:secure`` includes ``files`` (the default), requests must
originate from a privileged port (< 1024); otherwise the server returns
``403 Forbidden``. If the node has an ``AssetKey`` configured, the ``?assetkey=``
parameter must be present and match; a missing key returns
``401 Unauthorized`` and an incorrect key returns ``403 Forbidden``.

.. code-block:: console

   # Place files in the warewulf files directory:
   $ cp myfile.txt /var/lib/warewulf/files/
   $ mkdir -p /var/lib/warewulf/files/scripts
   $ cp setup.sh /var/lib/warewulf/files/scripts/

   # Fetch from a compute node:
   $ curl http://<server>:9873/files/myfile.txt?wwid=00:00:00:00:00:01
   $ curl http://<server>:9873/files/scripts/setup.sh?wwid=00:00:00:00:00:01

Directory listing is disabled; requests for a directory path return
``404 Not Found``.

Only relative symbolic links that resolve to a path inside the files
directory are followed. A file reached through an absolute link, even one that
points inside the files directory, or through a link that leads outside it,
returns ``404 Not Found``, both as a raw file and with ``?render``. Use relative
links within the files directory, and to serve a file from elsewhere on the
server, copy it into the files directory.

**Template rendering:** Adding the ``?render`` query parameter renders the file
as a Go template for the identified node, with the same template functions and
data available as in overlay templates. Without ``?render``, files are returned
as raw bytes. The path must refer to a ``.ww`` template file. If the path does
not end in ``.ww`` but a ``.ww``-suffixed version exists, that file is used
automatically. Using ``?render`` on a path where no ``.ww`` file can be found
returns ``400 Bad Request`` if the exact file exists, or ``404 Not Found`` if
neither form exists.

.. code-block:: console

   # Place a template in the files directory:
   $ echo 'hostname={{ .Hostname }}' > /var/lib/warewulf/files/info.ww

   # Fetch the raw template:
   $ curl http://<server>:9873/files/info.ww?wwid=00:00:00:00:00:01

   # Fetch the rendered template (explicit .ww suffix):
   $ curl 'http://<server>:9873/files/info.ww?render&wwid=00:00:00:00:00:01'

   # Fetch the rendered template (implicit .ww suffix):
   $ curl 'http://<server>:9873/files/info?render&wwid=00:00:00:00:00:01'

**Query parameters:** ``wwid``, ``assetkey``, ``render``

.. _server-routes-security:

Security
========

Several mechanisms are available to restrict access to provisioning routes.

Asset key validation
--------------------

If a node is configured with an ``AssetKey`` in ``nodes.conf``, the Warewulf
server will only respond to provisioning requests that include a matching
``?assetkey=`` query parameter. Requests with a missing or incorrect asset key
receive ``401 Unauthorized``. The asset key is typically a hardware-level
firmware string (an "asset tag") that is accessible only with root or physical
access. ``/efiboot/`` files are served without an asset key.

A discoverable node that has an asset key is discovered only by a request with
a matching ``?assetkey=``.

.. code-block:: console

   # wwctl node set node01 --asset "SYSTEM-ASSET-TAG"

Secure mode
-----------

``warewulf:secure`` in ``warewulf.conf`` selects the routes that require
requests to originate from a privileged TCP source port (port number less than
1024). Because only processes running as ``root`` can bind to privileged ports,
this prevents unprivileged users on a cluster node from downloading the
secured content.

* ``true`` (the default) secures ``/runtime/`` and ``/files/``.
* ``false`` secures no routes.
* ``all`` secures ``/runtime/``, ``/system/``, and ``/files/``, and any route
  added in a later release.
* A list secures the named routes: ``runtime``, ``system``, and ``files``.

Securing ``system`` requires the two-stage dracut boot, whose ``wwinit`` module
fetches the system overlay from a privileged port. iPXE and GRUB cannot choose
a source port, so a single-stage boot fails when ``system`` is secured. See
:ref:`booting with dracut`.

For the same reason, ``warewulf:secure`` never applies to the routes that
firmware uses, such as ``/ipxe/``, ``/efiboot/``, ``/grub/``, ``/kernel/``,
``/image/``, and ``/initramfs/``. Use asset keys and a dedicated provisioning
network to protect them.

TLS
---

When TLS is enabled in ``warewulf.conf``, the ``/runtime/`` route
rejects plain-HTTP requests with ``403 Forbidden``. Runtime overlays must be
fetched over HTTPS. Because iPXE and GRUB cannot handle HTTPS, the kernel,
image, and system overlay continue to be served over plain HTTP even when TLS
is enabled.

See :ref:`Security <server/security>` for instructions on enabling TLS and
generating certificates.
