==================
Unreleased Changes
==================

.. _overlay-config-migration:

Migrating site overlay templates to .Config
===========================================

Site overlays can now use the same server configuration paths as the
distribution overlays. When updating a template, replace the top-level
server variable and keep the rest of the path. For example,
``$.Dhcp.RangeStart`` becomes ``$.Config.DHCP.RangeStart``. References
to individual network devices, such as ``$netdev.Ipaddr``, continue to
refer to the device.

In host and node overlays, ``.Config`` points to a detached, filtered copy of
the controller's parsed configuration. It uses the native Go type
``*config.WarewulfYaml``. The copy clears the server comment, API subnet
allowlist, and image mount options. See :ref:`overlay-template-variables`
for the filtering rules and available methods.

The planned deprecation window is one or two releases. The maintainers have
yet to select the removal release. Rendering a site overlay logs one warning
per deprecated name per process. Use ``wwctl overlay info`` to identify these
names in a site template.

Direct template aliases such as ``{{ .Ipaddr }}`` work throughout this window.
If a site template serializes the template root with ``{{ toJson . }}``, the
19 old top-level keys disappear as soon as you upgrade. For example, update
JSON consumers to read the server address from ``Config.Ipaddr`` in place of
``Ipaddr``.
JSON includes the configuration fields. To include a computed value such as
``.Config.IpCIDR`` or ``.Config.Ipv6``, call the method in the template and
serialize its result.
For example, ``{{ dict "cidr" .Config.IpCIDR | toJson }}`` writes a JSON
object with a ``cidr`` field.

====================== =========================
Deprecated name        Replacement
====================== =========================
``.Ipaddr``            ``.Config.Ipaddr``
``.IpCIDR``            ``.Config.IpCIDR``
``.Netmask``           ``.Config.Netmask``
``.Network``           ``.Config.Network``
``.NetworkCIDR``       ``.Config.NetworkCIDR``
``.Interface``         ``.Config.Interface``
``.Ipaddr6``           ``.Config.Ipaddr6``
``.PrefixLen6``        ``.Config.PrefixLen6``
``.Interface6``        ``.Config.Interface6``
``.IpCIDR6``           ``.Config.IpCIDR6``
``.Network6``          ``.Config.Network6``
``.NetworkCIDR6``      ``.Config.NetworkCIDR6``
``.Ipv6``              ``.Config.Ipv6``
``.Dhcp``              ``.Config.DHCP``
``.Nfs``               ``.Config.NFS``
``.Ssh``               ``.Config.SSH``
``.Tftp``              ``.Config.TFTP``
``.Paths``             ``.Config.Paths``
``.Warewulf``          ``.Config.Warewulf``
====================== =========================
