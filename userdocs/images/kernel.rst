=============
Image Kernels
=============

Warewulf nodes require a Linux kernel to boot. As of Warewulf v4.6, the kernel
you wish to use must be present in the relevant image. Warewulf locates and
provisions the kernel automatically for any node configured to use that image.

You can see what kernels are available in imported images by using the ``wwctl
image kernels`` command.

.. code-block:: console

   # wwctl image kernels
   Image                Kernel                                              Version          Default  Nodes
   -----                ------                                              -------          -------  -----
   newroot-test         /boot/vmlinuz-5.14.0-427.37.1.el9_4.aarch64         5.14.0-427.37.1  true     0
   newroot-test         /lib/modules/5.14.0-427.37.1.el9_4.aarch64/vmlinuz  5.14.0-427.37.1  false    0
   rocky-8              /boot/vmlinuz-4.18.0-372.13.1.el8_6.x86_64          4.18.0-372.13.1  true     2
   rocky-8              /lib/modules/4.18.0-372.13.1.el8_6.x86_64/vmlinuz   4.18.0-372.13.1  false    0
   rocky-9.3            /lib/modules/5.14.0-362.13.1.el9_3.aarch64/vmlinuz  5.14.0-362.13.1  true     0
   rockylinux-9-custom  /lib/modules/5.14.0-427.40.1.el9_4.aarch64/vmlinuz  5.14.0-427.40.1  true     0

Kernel Version
==============

If an image includes multiple kernels, Warewulf uses the one with the highest
version by default, ignoring rescue kernels and debug kernels (such as
``+debug``, ``+64k-debug``, or ``+rt-debug``). Several kernels may
share that version: for example, a respin or rebuild of the same kernel, or a
variant such as ``+64k`` or ``+rt``. Warewulf then uses the first one found,
in the order that ``wwctl image kernels`` lists them.

The desired kernel may instead be selected by specifying a version or an
explicit path. A version selects the newest non-debug kernel with that version
prefix, matching whole parts of the version: ``5.14.0-427.3`` selects
``5.14.0-427.3.1`` but not ``5.14.0-427.31.1``. To select one of several
kernels with the same version, specify its path.

.. code-block:: console

   # wwctl node set n1 --kernelversion=4.18.0-372.13.1
   # wwctl node set n1 --kernelversion=/boot/vmlinuz-4.18.0-372.13.1.el8_6.x86_64
