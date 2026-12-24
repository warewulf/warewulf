============================
Debian and Ubuntu Quickstart
============================

Deploying Warewulf on Ubuntu 24.04, Ubuntu 26.04, or Debian 13.

Install Warewulf
================

The preferred way to install Warewulf on Debian and Ubuntu is using the deb
packages published in `GitHub releases`_. Each release has packages for each
supported distribution: the Debian revision names it, as in
``-1~ubuntu24.04``, ``-1~ubuntu26.04``, or ``-1~debian13``. Download
``warewulf`` for your distribution and architecture (``amd64`` or ``arm64``)
and ``warewulf-dracut``, then install them with ``apt``:

.. code-block:: bash

   apt install ./warewulf_*.deb ./warewulf-dracut_*.deb

This also installs the services Warewulf configures: ``dnsmasq`` (DHCP and
TFTP), ``nfs-kernel-server``, and ``ipxe``.

.. _GitHub releases: https://github.com/warewulf/warewulf/releases

.. note::

   The package installs ``/etc/dnsmasq.d/warewulf.conf``, which sets
   ``bind-dynamic`` so that dnsmasq binds only to the host's interface
   addresses. Without it, dnsmasq cannot start while ``systemd-resolved``
   listens on ``127.0.0.53:53``.

.. note::

   If ``isc-dhcp-server`` or ``tftpd-hpa`` were set up on this host before,
   stop them so that dnsmasq is the only DHCP and TFTP server. ``disable`` is
   not always enough for ``isc-dhcp-server``, which Debian starts from an init
   script; mask the units instead:

   .. code-block:: bash

      systemctl mask --now isc-dhcp-server tftpd-hpa

Install Warewulf from source
----------------------------

If you prefer, you can also install Warewulf from source. Warewulf needs a
newer Go than these distributions ship: on Ubuntu, install it from the
``ppa:longsleep/golang-backports`` PPA; on Debian 13, from ``trixie-backports``.

.. code-block:: bash

   # Ubuntu
   add-apt-repository ppa:longsleep/golang-backports
   # Debian 13
   echo "deb http://deb.debian.org/debian trixie-backports main" >/etc/apt/sources.list.d/backports.list

   apt update
   apt install git make gcc golang-1.26-go libgpgme-dev python3-dev \
     dnsmasq nfs-kernel-server ipxe squashfs-tools cpio
   export PATH=/usr/lib/go-1.26/bin:$PATH

   git clone https://github.com/warewulf/warewulf.git
   cd warewulf
   PREFIX=/usr/local make defaults
   make install
   cp etc/warewulf.conf-debian /usr/local/etc/warewulf/warewulf.conf
   cp debian/dnsmasq-warewulf.conf /etc/dnsmasq.d/warewulf.conf

``etc/warewulf.conf-debian`` is the configuration the deb packages ship, set up
for dnsmasq and for the iPXE binaries in ``/usr/lib/ipxe``.

Configure the firewall
======================

Nodes need to reach the server for DHCP, TFTP, NFS, and the Warewulf service
(TCP ports 9873 and 9874). On Ubuntu, which uses ``ufw``, the simplest
approach is to allow all traffic on the cluster's private network interface
(``eth1`` here):

.. code-block:: bash

   ufw allow in on eth1

If you use firewalld instead, restart it to register Warewulf's service file,
add the services to the default zone, and reload:

.. code-block:: bash

   systemctl restart firewalld
   firewall-cmd --permanent --add-service=warewulf
   firewall-cmd --permanent --add-service=dhcp
   firewall-cmd --permanent --add-service=nfs
   firewall-cmd --permanent --add-service=tftp
   firewall-cmd --reload

Configure Warewulf
==================

Edit the file ``/etc/warewulf/warewulf.conf`` and set the address of your
cluster's private network interface and the DHCP range. Here are the settings
that matter for this guide, assuming the private interface is
``10.0.0.1/22``:

.. code-block:: yaml

   ipaddr: 10.0.0.1
   netmask: 255.255.252.0
   dhcp:
     enabled: true
     range start: 10.0.1.1
     range end: 10.0.1.255
     systemd name: dnsmasq
     overlays: dnsmasq
   tftp:
     enabled: true
     systemd name: dnsmasq
     overlays: dnsmasq,tftproot
     ipxe:
       00:09: snponly.efi
       00:00: undionly.kpxe
       00:0B: ipxe-arm64.efi
       00:07: snponly.efi
   nfs:
     enabled: true
     export paths:
     - path: /home
       export options: rw,sync
     - path: /opt
       export options: ro,sync,no_root_squash
     systemd name: nfs-server
     overlays: nfsd

.. note::

   The DHCP range from ``10.0.1.1`` to ``10.0.1.255`` is dedicated for
   DHCP during node boot and should not overlap with any static IP
   address assignments.

.. note::

   Ubuntu 24.04's ``ipxe`` package has no arm64 iPXE binary, so arm64 nodes
   cannot boot iPXE from ``/usr/lib/ipxe/ipxe-arm64.efi`` there. (Ubuntu 26.04
   and Debian 13 include it.) Either boot arm64 nodes with GRUB (see
   :doc:`/server/bootloaders`), or install ``grub-ipxe``, which provides
   ``/boot/ipxe-arm64.efi``, and set ``00:0B: /boot/ipxe-arm64.efi``. An
   absolute path like this works for booting over TFTP, but ``warewulfd`` does
   not serve it for UEFI HTTP boot. ``grub-ipxe`` also adds iPXE entries to
   the server's own GRUB menu.

Enable and start the Warewulf service
=====================================

Warewulf provides a service, ``warewulfd``, which responds to node boot
requests. The package does not enable or start it.

.. code-block:: bash

   systemctl enable --now warewulfd

Configure system services automatically
=======================================

There are a number of services and configurations that Warewulf relies
on to operate. You can configure all such services with ``wwctl
configure --all``.

.. code-block:: bash

   wwctl configure --all

This writes the dnsmasq configuration to ``/etc/dnsmasq.d/``, copies the iPXE
binaries to ``/srv/tftp/warewulf``, configures the NFS exports, and restarts
dnsmasq and the NFS server.

Add an OS image
===============

This will pull a basic OS image from the GitHub Container Registry and set it
for the "default" node profile. Images are also available for Ubuntu 26.04
(``warewulf-ubuntu:26.04``) and Debian 13 (``warewulf-debian:13``).

.. code-block:: bash

   wwctl image import docker://ghcr.io/warewulf/warewulf-ubuntu:24.04 ubuntu-24.04 --build
   wwctl profile set default --image ubuntu-24.04

Configure the default node profile
==================================

In this example, all nodes share the netmask and gateway
configuration, so we can set them in the default profile.

.. code-block:: bash

   wwctl profile set -y default --netmask=255.255.252.0 --gateway=10.0.0.1
   wwctl profile list

Add a node
==========

Adding nodes can be done while setting configurations in one
command. Here we set the name and IP address of the default interface; and
setting the node to be discoverable causes the HW address to be added
to the configuration as the node boots.

The Debian and Ubuntu images configure the network with ifupdown, which
names the interface it configures, so the network device needs a name
(``--netdev``). Warewulf renames the interface with that HW address to it.

Node names must be unique. If you are managing multiple clusters with
overlapping names, distinguish them using dot notation.

.. code-block:: bash

   wwctl node add n1 --netdev=eth0 --ipaddr=10.0.2.1 --discoverable=true
   wwctl node list -a n1

The full node configuration comes from both cascading profiles and
node configurations which always supersede profile configurations.

Build overlays
==============

The default configuration should cause node overlays to be built automatically
when they are required; but you can build them explicitly, just to be sure.

.. code-block:: bash

   # you can also supply an `n1` argument to build for the specific node
   wwctl overlay build

Boot
====

Turn on your compute node and watch it boot!
