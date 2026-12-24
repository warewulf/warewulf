-include Defaults.mk

# Linux distro (try and set to /etc/os-release ID)
OS_REL := $(shell sh -c '. /etc/os-release; echo $$ID')
OS_LIKE_REL := $(shell sh -c '. /etc/os-release; echo $$ID_LIKE' 2>/dev/null)
OS ?= $(OS_REL)

# Distro family used to select OS-specific defaults: OS plus, when OS was
# autodetected, the /etc/os-release ID_LIKE list (e.g. "opensuse-leap suse
# opensuse" on openSUSE Leap, "linuxmint ubuntu debian" on Linux Mint)
ifeq ($(OS),$(OS_REL))
  OS_FAMILY := $(OS) $(OS_LIKE_REL)
else
  OS_FAMILY := $(OS)
endif

ARCH_REL := $(shell uname -p)
ARCH ?= $(ARCH_REL)

# List of variables to save and replace in files
VARLIST := OS

# Project Information
VARLIST += WAREWULF VERSION RELEASE
WAREWULF ?= warewulf
VERSION ?= $(shell scripts/rpm-version.sh $$(scripts/get-version.sh))
RELEASE ?= $(shell scripts/rpm-release.sh $$(scripts/get-version.sh))

# Use LSB-compliant paths if OS is known
ifneq ($(OS),)
  USE_LSB_PATHS := true
endif

# Always default to GNU autotools default paths if PREFIX has been redefined
ifdef PREFIX
  USE_LSB_PATHS := false
endif

# System directory paths
VARLIST += PREFIX BINDIR SYSCONFDIR SRVDIR DATADIR MANDIR DOCDIR LOCALSTATEDIR RELEASE CACHEDIR
# When building from source on a system without an OS-release-detected install
# (i.e. not a distro package build), default to /opt/warewulf to avoid
# conflicts with package-manager-installed files. Distro packagers and users
# who prefer /usr/local can override with: make PREFIX=/usr/local install
ifeq ($(USE_LSB_PATHS),)
  PREFIX ?= /opt/warewulf
else
  PREFIX ?= /usr/local
endif
BINDIR ?= $(PREFIX)/bin
SYSCONFDIR ?= $(PREFIX)/etc
DATADIR ?= $(PREFIX)/share
MANDIR ?= $(DATADIR)/man
DOCDIR ?= $(DATADIR)/doc

ifeq ($(USE_LSB_PATHS),true)
  SRVDIR ?= /srv
  LOCALSTATEDIR ?= /var/local
else
  SRVDIR ?= $(PREFIX)/srv
  LOCALSTATEDIR ?= $(PREFIX)/var
endif
CACHEDIR ?= $(LOCALSTATEDIR)/cache

# OS-Specific Service Locations
VARLIST += TFTPDIR FIREWALLDDIR SYSTEMDDIR BASHCOMPDIR LOGROTATEDIR DRACUTMODDIR
SYSTEMDDIR ?= /usr/lib/systemd/system
BASHCOMPDIR ?= /etc/bash_completion.d
FIREWALLDDIR ?= /usr/lib/firewalld/services
LOGROTATEDIR ?= /etc/logrotate.d
DRACUTMODDIR ?= /usr/lib/dracut/modules.d
SOSPLUGINS ?= /usr/lib/python3.9/site-packages/sos/report/plugins
ifneq (,$(filter suse,$(OS_FAMILY)))
  TFTPDIR ?= /srv/tftpboot
endif
ifneq (,$(filter debian ubuntu,$(OS_FAMILY)))
  TFTPDIR ?= /srv/tftp
endif
# Default to Red Hat / Rocky Linux
TFTPDIR ?= /var/lib/tftpboot

# OS-Specific service names and iPXE binaries baked into the default
# warewulf.conf. These differ between distribution packages (e.g. the
# DHCP and TFTP systemd units and the names of the iPXE EFI binaries
# shipped by each distro's ipxe package).
VARLIST += DHCPDSYSTEMDNAME TFTPSYSTEMDNAME IPXEEFI IPXEARM64EFI
ifneq (,$(filter debian ubuntu,$(OS_FAMILY)))
  DHCPDSYSTEMDNAME ?= dnsmasq
  TFTPSYSTEMDNAME ?= dnsmasq
  IPXEEFI ?= snponly.efi
  IPXEARM64EFI ?= ipxe-arm64.efi
endif
# Default to Red Hat / Rocky Linux
DHCPDSYSTEMDNAME ?= dhcpd
TFTPSYSTEMDNAME ?= tftp
IPXEEFI ?= ipxe-snponly-x86_64.efi
IPXEARM64EFI ?= arm64-efi/snponly.efi

# Warewulf directory paths
VARLIST += WWCLIENTDIR WWCONFIGDIR WWPROVISIONDIR WWOVERLAYDIR WWCHROOTDIR WWTFTPDIR WWDOCDIR IPXESOURCE SOSPLUGINS WWFILESDIR
WWCONFIGDIR ?= $(SYSCONFDIR)/$(WAREWULF)
WWPROVISIONDIR ?= $(LOCALSTATEDIR)/$(WAREWULF)/provision
WWOVERLAYDIR ?= $(LOCALSTATEDIR)/$(WAREWULF)/overlays
WWCHROOTDIR ?= $(LOCALSTATEDIR)/$(WAREWULF)/chroots
WWFILESDIR ?= $(LOCALSTATEDIR)/$(WAREWULF)/files
WWTFTPDIR ?= $(TFTPDIR)/$(WAREWULF)
WWDOCDIR ?= $(DOCDIR)/$(WAREWULF)
WWCLIENTDIR ?= /warewulf

CONFIG := $(shell pwd)

ifneq (,$(filter debian ubuntu,$(OS_FAMILY)))
  IPXESOURCE ?= /usr/lib/ipxe
endif
# Default to Red Hat / Rocky Linux
IPXESOURCE ?= $(PREFIX)/share/ipxe

# helper functions
godeps=$(shell 2>/dev/null go list -mod vendor -deps -f '{{if not .Standard}}{{ $$dep := . }}{{range .GoFiles}}{{$$dep.Dir}}/{{.}} {{end}}{{end}}' $(1) | sed "s%$(shell pwd)/%%g")

# use GOPROXY for older git clients and speed up downloads
GOPROXY ?= https://proxy.golang.org
export GOPROXY

# built tags needed for wwbuild binary
WW_GO_BUILD_TAGS := containers_image_openpgp containers_image_ostree

# Licenses allowed for Go dependencies (scripts/licenses.sh check). Adding one
# needs maintainer review. The RPM's License: tag is built from this list.
LICENSES_ALLOWED := Apache-2.0,BSD-2-Clause,BSD-3-Clause,ISC,MIT,MPL-2.0,Unlicense
empty :=
space := $(empty) $(empty)
comma := ,
VARLIST += SPEC_LICENSE
SPEC_LICENSE := $(subst $(space), AND ,$(sort BSD-3-Clause $(subst $(comma),$(space),$(LICENSES_ALLOWED))))

.PHONY: defaults
defaults: Defaults.mk

Defaults.mk:
	printf " $(foreach V,$(VARLIST),$V := $(strip $($V))\n)" >Defaults.mk
