=============
Cluster Nodes
=============

Warewulf cluster node configuration is persisted in ``nodes.conf`` (also known
as the "node registry" or "node database"). Editing this file directly is
supported; but it is often better to manage it using the ``wwctl`` command.

.. note::

   The ``nodes.conf`` file is a YAML document that can be edited directly or
   managed with configuration management; but its internal structure is
   technically undocumented and subject to change between versions. After
   Warewulf v4.6.0, the ``wwctl upgrade nodes`` command can be used to update a
   ``nodes.conf`` from a previous Warewulf v4 version.

Comments in ``nodes.conf`` are kept when ``wwctl`` writes the file. A comment
stays with the node, profile, or field it is written above or beside, and is
removed along with a deleted node or profile.

.. code-block:: yaml

   nodes:
     # Replaced motherboard 2026-12-01
     n1:
       comment: compute node # rack 4

.. warning::
   
   When ``nodes.conf`` is edited directly, ``warewulfd`` must be restarted to reflect the changes.

   .. code-block:: shell

      systemctl restart warewulfd.service


Adding a Cluster Node
=====================

Adding a cluster node is as simple as running ``wwctl node add``.

.. code-block:: console

   # wwctl node add n1 --ipaddr=10.0.2.1
   Added node: n1

Several nodes can be added with a node range. In this case, the provided IP
address is automatically incremented.

.. code-block:: console

   # wwctl node add n[2-4] --ipaddr=10.0.2.2
   Added node: n2
   Added node: n3
   Added node: n4

   # wwctl node list --net n[1-4]
   NODE  NETWORK  HWADDR  IPADDR    GATEWAY  DEVICE
   ----  -------  ------  ------    -------  ------
   n1    default  --      10.0.2.1  <nil>    --
   n2    default  --      10.0.2.2  <nil>    --
   n3    default  --      10.0.2.3  <nil>    --
   n4    default  --      10.0.2.4  <nil>    --


Listing Nodes
=============

Once you have configured one or more nodes, you can list them and their
attributes with ``wwctl node list``.

.. code-block:: console

   # wwctl node list n[1-5]
   NODE NAME  PROFILES  NETWORK
   ---------  --------  -------
   n1         default   --
   n2         default   --
   n3         default   --
   n4         default   --
   n5         default   --

You can also see the node's full attribute list by specifying ``--all``.

.. code-block:: console

   # wwctl node list --all n1
   NODE  FIELD             SOURCE   VALUE
   ----  -----             ------   -----
   n1    Profiles          --       default
   n1    Comment           default  This profile is automatically included for each node
   n1    Ipxe              default  default
   n1    RuntimeOverlay    default  hosts,ssh.authorized_keys
   n1    SystemOverlay     default  wwinit,wwclient,fstab,hostname,ssh.host_keys,issue,resolv,udev.netname,systemd.netname,ifcfg,ifupdown,NetworkManager,wicked,ignition
   n1    Kernel.Args       default  quiet,crashkernel=no
   n1    Init              default  /sbin/init
   n1    Root              default  initramfs
   n1    Resources[fstab]  default  [{"file":"/home","mntops":"defaults,nofail","spec":"warewulf:/home","vfstype":"nfs"},{"file":"/opt","mntops":"defaults,noauto,nofail,ro","spec":"warewulf:/opt","vfstype":"nfs"}]


Setting Node Fields
===================

Node fields are set using the ``wwctl node set`` command. A list of all
available fields is available with ``wwctl node set --help``.

When assigning an image with ``--image``, the image must already exist in
Warewulf. A missing image causes the command to exit before saving changes.

You can also edit nodes as YAML data in an interactive editor using ``wwctl node
edit`` (or profiles with ``wwctl profile edit``). The editor shows the comments
from ``nodes.conf`` for the nodes being edited, and comments added, changed, or
removed there are saved. Before saving, ``wwctl`` says how many nodes would lose
all of their comments.

If none of the nodes being edited has a comment, the file instead starts with a
``# DISCARD COMMENTS`` line and a commented-out template of the node fields.
Comments in the editor are then not saved unless that line is deleted, along
with any other comment that shouldn't be saved, such as the template.

List values
-----------

Some node fields, such as overlays and kernel arguments, accept a list of values.
These may be specified as a comma-separated list or as multiple arguments.

To include an explicit comma in the value, enclose the value in inner-quotes.

.. code-block:: shell

   wwctl node set n1 \
     --kernelargs 'quiet,crashkernel=no,nosplash' \
     --kernelargs='"console=ttyS0,115200"'

Un-setting Node Fields
----------------------

Node fields can be cleared using the ``wwctl node unset`` command. Each field is
specified as a boolean flag; the field is cleared when the flag is present.

.. code-block:: shell

   wwctl node unset n1 --image
   wwctl node unset n1 --kernelargs

To unset fields on a specific network interface, disk, partition, or filesystem,
use the scoping flags ``--netname``, ``--diskname``, ``--partname``, and
``--fsname``.

.. code-block:: shell

   wwctl node unset n1 --netname=secondary --ipaddr

If a scoping flag is given without any sub-field flags, the entire named
sub-entity is removed. For ``--partname``, an optional ``--diskname`` scopes
the deletion to a specific disk; without it, the named partition is removed
from all disks.

.. code-block:: shell

   wwctl node unset n1 --netname=secondary
   wwctl node unset n1 --partname=swap --diskname=/dev/vda

Tags can be selectively removed with ``--tag``, ``--nettag``, and
``--ipmitag``.

.. code-block:: shell

   wwctl node unset n1 --tag=localtime
   wwctl node unset n1 --nettag=DNS1

A full list of available flags is shown by ``wwctl node unset --help``.

.. note::

   You can also un-set some fields by setting their value to ``UNDEF`` or
   ``UNSET`` with ``wwctl node set``.

   .. code-block:: shell

      wwctl node set n1 --image=UNDEF

Configuring an Image
====================

One of the main things to configure for a cluster node is the image that it
should provision.

.. code-block:: shell

   wwctl node set n1 \
     --image=rockylinux-9

Images are covered in more detail :ref:`in their own section. <images>`

Configuring the Network
=======================

By default, network configurations are applied to a "default" network interface.

.. code-block:: shell

  wwctl node set n1 \
    --netdev=eno1 \
    --hwaddr=00:00:00:00:00:01 \
    --ipaddr=10.0.2.1 \
    --netmask=255.255.255.0

A hardware address (``--hwaddr``) must be a valid MAC address: Ethernet,
EUI-64, or InfiniBand, in any notation that Go's ``net.ParseMAC`` accepts, such
as ``00-00-00-00-00-01`` or ``0000.0000.0001``. Warewulf stores and renders it
in lower-case, colon-separated form (``00:00:00:00:00:01``). Any other value is
rejected by ``wwctl node set`` and the REST API. An invalid value already in
``nodes.conf``, or given in ``wwctl node edit`` or ``wwctl node import``, is
logged and ignored. ``--hwaddr=UNDEF`` removes it.

Network interface configuration is covered in more detail :ref:`in its own
section. <node-network>`

Node Discovery
==============

The MAC / hardware address (``--hwaddr``) of a cluster node can be automatically
discovered by marking the node ``--discoverable``. If a node attempts to
provision against Warewulf using an interface that is unknown to Warewulf, its
hardware address becomes associated with the first discoverable node. (Multiple
discoverable nodes are sorted lexically, first by cluster, then by ID.) Only a
valid MAC address (Ethernet, EUI-64, or InfiniBand) is discovered; requests
with any other hardware address are treated as coming from an unknown node.

Once a node has been discovered its "discoverable" field is automatically
cleared.

Any request that reaches the Warewulf server from an unknown hardware address
can claim a discoverable node, so mark nodes discoverable only while you are
adding them. To restrict which machine can claim a discoverable node, set its
asset key first: a discoverable node with an asset key is discovered only by a
request with a matching asset tag.

.. code-block:: shell

   wwctl node set n1 --asset "SYSTEM-ASSET-TAG" --discoverable=true

Tags
====

Cluster nodes support multiple key-value pair tags. Tags may be applied to the
node directly, to network interfaces, and even to IPMI interfaces.

.. code-block:: shell

   wwctl node set n1 --tagadd="localtime=UTC"
   wwctl node set n1 --nettagadd="DNS1=1.1.1.1"

.. _nodes-resources:

Resources
=========

Cluster nodes support generic "resources" that may hold arbitrarily complex YAML
data. This data, along with tags, may be used by both distribution and site
overlays.

.. code-block:: yaml

   nodeprofiles:
     default:
       resources:
         fstab:
           - spec: warewulf:/home
             file: /home
             vfstype: nfs
             mntops: defaults
             freq: 0
             passno: 0
           - spec: warewulf:/opt
             file: /opt
             vfstype: nfs
             mntops: defaults,ro
             freq: 0
             passno: 0

Resources can only be managed with ``wwctl node edit``.

Importing Nodes From a File
===========================

You can import nodes into Warewulf by using the ``wwctl node import`` command.
The file used must be in YAML format.

.. warning::
   Importing a node configuration will fully overwrite the existing settings, 
   including any customizations not present in the import file. If the node 
   already exists and you wish to update it, ensure that the import file 
   includes all the options you want to retain.

The YAML file must be a mapping of node names to their attributes, where each
node is represented as a dictionary of attributes. To simplify the creation of
the YAML file, you can use the wwctl node export command to export the current
node configuration to a YAML file. This exported file can serve as a template
for creating new nodes.

A minimal example of a YAML file looks like this:

.. code-block:: yaml

   n1:
      profiles:
         - default
      image name: rockylinux-9
      ipxe template: default
      kernel:
         args:
            - quiet
            - crashkernel=no
            - nosplash
            - console=ttyS0,115200
      network devices:
         default:
            type: ethernet
            device: eno1
            hwaddr: "00:00:00:00:00:01"
            ipaddr: 10.0.2.1
            netmask: 255.255.255.0
            gateway: 172.16.131.1
            tags:
            DNS1: 1.1.1.1
      primary network: default

This can be imported with the following command:

.. code-block:: shell

   wwctl node import /path/to/nodes.yaml
