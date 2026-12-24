.DEFAULT_GOAL := help

.PHONY: all
all: build

##@ General

# https://gist.github.com/prwhite/8168133
# Maybe use https://github.com/drdv/makefile-doc in the future
help: ## Display this help
	@awk 'BEGIN {FS = ":.*##"; printf "The Warewulf Makefile\n\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
	@echo
	@echo "Define OFFLINE_BUILD=1 to avoid requiring network access."

include Variables.mk
include Tools.mk

##@ Build

.PHONY: version
version: ## Build version
	@echo $(VERSION)

WWCLIENTS = wwclient wwclient.x86_64 wwclient.aarch64

# Host overlays, installed 0750 since they configure services on the
# Warewulf server. "hosts" is excluded since it is also assigned to nodes.
HOSTOVERLAYS = dhcpd dnsmasq nfsd ssh.wwctl tftproot

.PHONY: build
build: wwctl $(WWCLIENTS) etc/bash_completion.d/wwctl ## Build the Warewulf binaries

.PHONY: docs
docs: man_pages reference ## Build the documentation

.PHONY: spec
spec: warewulf.spec ## Create an RPM spec file

.PHONY: dist
dist: $(config) ## Create a distributable source tarball
	$(eval TMPDIR := $(shell mktemp -d))
	mkdir -p $(TMPDIR)/$(WAREWULF)-$(VERSION)
	git ls-files >$(TMPDIR)/dist-files
	tar -c --files-from $(TMPDIR)/dist-files | tar -C $(TMPDIR)/$(WAREWULF)-$(VERSION) -x
	test -d vendor/ && cp -a vendor/ $(TMPDIR)/$(WAREWULF)-$(VERSION) || :
	test -f LICENSE_DEPENDENCIES.md && cp LICENSE_DEPENDENCIES.md $(TMPDIR)/$(WAREWULF)-$(VERSION) || :
	test -d third-party/ && cp -a third-party/ $(TMPDIR)/$(WAREWULF)-$(VERSION) || :
	scripts/get-version.sh >$(TMPDIR)/$(WAREWULF)-$(VERSION)/VERSION
	tar -C $(TMPDIR) -czf $(WAREWULF)-$(VERSION).tar.gz $(WAREWULF)-$(VERSION)
	rm -rf $(TMPDIR)

RPMDIR = $(HOME)/rpmbuild
.PHONY: rpm
rpm: spec dist ## Create an RPM package
	@mkdir -p $(RPMDIR)/{BUILD,RPMS,SOURCES,SPECS,SRPMS}
	cp $(WAREWULF)-$(VERSION).tar.gz $(RPMDIR)/SOURCES/
	rpmbuild -bb warewulf.spec

DEBDIR = .debbuild
.PHONY: deb
deb: dist ## Create a Debian package
	rm -rf $(DEBDIR)
	mkdir -p $(DEBDIR)
	cp $(WAREWULF)-$(VERSION).tar.gz $(DEBDIR)/$(WAREWULF)_$(VERSION).orig.tar.gz
	tar -C $(DEBDIR) -xzf $(DEBDIR)/$(WAREWULF)_$(VERSION).orig.tar.gz
	scripts/gen-deb-changelog.sh $(VERSION) "$$(git log -1 --format=%cD)" $(DEBDIR)/$(WAREWULF)-$(VERSION)/debian/changelog
	cd $(DEBDIR)/$(WAREWULF)-$(VERSION) && dpkg-buildpackage -us -uc -b
	@echo "Built packages in $(DEBDIR)/"

config = include/systemd/warewulfd.service \
	internal/pkg/config/buildconfig.go \
	internal/pkg/config/dhcp.go \
	warewulf.spec
.PHONY: config
config: $(config)

$(config): Defaults.mk

%: %.in
	sed -ne "$(foreach V,$(VARLIST),s,@$V@,$(strip $($V)),g;)p" $@.in >$@

wwctl: $(config) $(call godeps,cmd/wwctl/main.go)
	GOOS=linux go build -mod vendor -tags "$(WW_GO_BUILD_TAGS)" -o wwctl cmd/wwctl/main.go

wwclient: $(config) $(call godeps,cmd/wwclient/main.go)
	CGO_ENABLED=0 GOOS=linux GOAMD64=v1 go build -mod vendor -a -ldflags "-extldflags -static -s -w" -o wwclient cmd/wwclient/main.go

wwclient.x86_64: $(config) $(call godeps,cmd/wwclient/main.go)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -mod vendor -a -ldflags "-extldflags -static -s -w" -o wwclient.x86_64 cmd/wwclient/main.go

wwclient.aarch64: $(config) $(call godeps,cmd/wwclient/main.go)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod vendor -a -ldflags "-extldflags -static -s -w" -o wwclient.aarch64 cmd/wwclient/main.go

.PHONY: man_pages
man_pages: wwctl $(wildcard docs/man/man5/*.5)
	mkdir -p docs/man/man1
	./wwctl --emptyconf genconfig man docs/man/man1
	gzip --force docs/man/man1/*.1
	for manpage in docs/man/man5/*.5; do gzip <$${manpage} >$${manpage}.gz; done

etc/bash_completion.d/wwctl: wwctl
	mkdir -p etc/bash_completion.d/
	./wwctl --emptyconf completion bash >etc/bash_completion.d/wwctl

.PHONY: reference
reference: wwctl
	mkdir -p userdocs/reference
	./wwctl --emptyconf genconfig reference userdocs/reference/

latexpdf: reference
	SPHINXOPTS='-t pdf -D release=$(VERSION)' make -C userdocs latexpdf

##@ Development

vendor: ## Create the vendor directory (if it does not exist)
	go mod vendor

.PHONY: tidy
tidy: ## Clean up golang dependencies
	go mod tidy

.PHONY: fmt
fmt: ## Update source code formatting
	go fmt ./...

.PHONY: lint
lint: $(config) ## Run the linter
	$(GOLANGCI_LINT) run --build-tags "$(WW_GO_BUILD_TAGS)" --timeout=5m ./...

.PHONY: staticcheck
staticcheck: $(GOLANG_STATICCHECK) $(config) ## Run static code check
	$(GOLANG_STATICCHECK) ./...

.PHONY: shellcheck
shellcheck: ## Check shell scripts for portability
	files=$$(grep -rlE '^#!(/usr)?/bin/(env )?(ba)?sh' --exclude='*.ww' --exclude='*.go' dracut/modules.d overlays .github/scripts) \
	    && $(SHELLCHECK) --severity=warning $$files

.PHONY: deadcode
# Capture output and status separately: piping the tool into wc would hide a
# panic or other nonzero exit behind an empty line count.
deadcode: $(config) ## Check for unused code
	@out=$$($(GOLANG_DEADCODE) -test ./... 2>&1); status=$$?; \
	if [ -n "$$out" ]; then printf '%s\n' "$$out" >&2; fi; \
	test $$status = 0 && test -z "$$out"

.PHONY: vet
vet: $(config) ## Check for invalid code
	go vet ./...

.PHONY: test
test: $(config) ## Run full test suite
	TZ=UTC go test ./...

.PHONY: test-tpmsim
test-tpmsim: $(config) ## Run TPM attestation tests against a software TPM (needs swtpm)
	TZ=UTC go test -tags tpmsim ./internal/app/wwclient/

.PHONY: test-cover
test-cover: $(config) ## Generate a coverage report for the test suite
	rm -rf coverage
	mkdir coverage
	go list -f '{{if gt (len .TestGoFiles) 0}}"TZ=UTC go test -covermode count -coverprofile {{.Name}}.coverprofile -coverpkg ./... {{.ImportPath}}"{{end}}' ./... | xargs -I {} bash -c {}
	echo "mode: count" >coverage/cover.out
	grep -h -v "^mode:" *.coverprofile >>"coverage/cover.out"
	rm *.coverprofile
	go tool cover -html=coverage/cover.out -o=coverage/cover.html

.PHONY: LICENSE_DEPENDENCIES.md
LICENSE_DEPENDENCIES.md: $(GOLANG_LICENSES) $(config)
	$(LICENSES_ENV) scripts/licenses.sh report >$@.tmp
	mv $@.tmp $@

.PHONY: third-party
third-party: $(GOLANG_LICENSES) $(config)
	$(LICENSES_ENV) scripts/licenses.sh save $@

.PHONY: licenses
licenses: LICENSE_DEPENDENCIES.md third-party ## Generate LICENSE_DEPENDENCIES.md and third-party/

.PHONY: licensecheck
licensecheck: $(GOLANG_LICENSES) $(config) ## Check that dependencies use allowed licenses
	$(LICENSES_ENV) scripts/licenses.sh check

LICENSES_ENV = GOLANG_LICENSES=$(GOLANG_LICENSES) LICENSES_ALLOWED=$(LICENSES_ALLOWED) WW_GO_BUILD_TAGS="$(WW_GO_BUILD_TAGS)"

.PHONY: cleanconfig
cleanconfig:
	rm -f $(config)
	rm -rf etc/bash_completion.d/

.PHONY: cleantest
cleantest:
	rm -rf *.coverprofile

.PHONY: cleandist
cleandist:
	rm -f $(WAREWULF)-$(VERSION).tar.gz LICENSE_DEPENDENCIES.md
	rm -rf .dist/ third-party/

.PHONY: cleandeb
cleandeb:
	rm -rf $(DEBDIR)

.PHONY: cleanmake
cleanmake:
	rm -f Defaults.mk

.PHONY: cleanbin
cleanbin:
	rm -f $(WWCLIENTS)
	rm -f wwctl
	rm -f update_configuration

.PHONY: cleandocs
cleandocs:
	rm -rf userdocs/_*
	rm -rf userdocs/reference/*
	rm -rf docs/man/man1
	rm -rf docs/man/man5/*.gz

.PHONY: cleanvendor
cleanvendor:
	rm -rf vendor

.PHONY: clean
clean: cleanconfig cleantest cleandist cleandeb cleantools cleanmake cleanbin cleandocs ## Remove built configuration, docs, binaries, and artifacts

##@ Installation

.PHONY: install
install: build docs ## Install Warewulf from source
	install -d -m 0755 $(DESTDIR)$(BINDIR)
	install -d -m 0755 $(DESTDIR)$(WWCHROOTDIR)
	install -d -m 0755 $(DESTDIR)$(WWOVERLAYDIR)
	install -d -m 0755 $(DESTDIR)$(WWPROVISIONDIR)
	install -d -m 0755 $(DESTDIR)$(DATADIR)/warewulf/overlays/tftproot/rootfs/$(TFTPDIR)/warewulf/
	install -d -m 0755 $(DESTDIR)$(WWCONFIGDIR)/examples
	install -d -m 0755 $(DESTDIR)$(WWCONFIGDIR)/ipxe
	install -d -m 0755 $(DESTDIR)$(WWCONFIGDIR)/grub
	install -d -m 0755 $(DESTDIR)$(BASHCOMPDIR)
	install -d -m 0755 $(DESTDIR)$(MANDIR)/man1
	install -d -m 0755 $(DESTDIR)$(MANDIR)/man5
	install -d -m 0755 $(DESTDIR)$(WWDOCDIR)
	install -d -m 0755 $(DESTDIR)$(FIREWALLDDIR)
	install -d -m 0755 $(DESTDIR)$(LOGROTATEDIR)
	install -d -m 0755 $(DESTDIR)$(SYSTEMDDIR)
	install -d -m 0755 $(DESTDIR)$(IPXESOURCE)
	install -d -m 0755 $(DESTDIR)$(DATADIR)/warewulf
	# wwctl genconfig to get the compiled in paths to warewulf.conf
	install -d -m 0755 $(DESTDIR)$(DATADIR)/warewulf/bmc
	test -f $(DESTDIR)$(WWCONFIGDIR)/warewulf.conf || ./wwctl --warewulfconf etc/warewulf.conf genconfig warewulfconf print> $(DESTDIR)$(WWCONFIGDIR)/warewulf.conf
	test -f $(DESTDIR)$(WWCONFIGDIR)/auth.conf || install -m 0600 etc/auth.conf $(DESTDIR)$(WWCONFIGDIR)
	test -f $(DESTDIR)$(WWCONFIGDIR)/nodes.conf || install -m 0644 etc/nodes.conf $(DESTDIR)$(WWCONFIGDIR)
	for f in etc/examples/*.ww; do install -m 0644 $$f $(DESTDIR)$(WWCONFIGDIR)/examples/; done
	for f in etc/ipxe/*.ipxe; do install -m 0644 $$f $(DESTDIR)$(WWCONFIGDIR)/ipxe/; done
	for f in lib/warewulf/bmc/*.tmpl; do install -m 0644 $$f $(DESTDIR)$(DATADIR)/warewulf/bmc; done
	install -m 0644 etc/grub/grub.cfg.ww $(DESTDIR)$(WWCONFIGDIR)/grub/grub.cfg.ww
	install -m 0644 etc/logrotate.d/warewulfd.conf $(DESTDIR)$(LOGROTATEDIR)/warewulfd.conf
	(cd overlays && find * -path '*/internal' -prune -o -type f -exec install -D -m 0644 {} $(DESTDIR)$(DATADIR)/warewulf/overlays/{} \;)
	(cd overlays && find * -path '*/internal' -prune -o -type d -exec mkdir -pv $(DESTDIR)$(DATADIR)/warewulf/overlays/{} \;)
	(cd overlays && find * -path '*/internal' -prune -o -type l -exec cp -av {} $(DESTDIR)$(DATADIR)/warewulf/overlays/{} \;)
	chmod 0755 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwinit/rootfs/init
	chmod 0755 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwinit/rootfs/$(WWCLIENTDIR)/run-init
	chmod 0755 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwinit/rootfs/$(WWCLIENTDIR)/run-wwinit.d
	chmod 0600 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwinit/rootfs/$(WWCLIENTDIR)/config.ww
	chmod 0600 $(DESTDIR)$(DATADIR)/warewulf/overlays/ssh.host_keys/rootfs/etc/ssh/ssh*
	chmod 0644 $(DESTDIR)$(DATADIR)/warewulf/overlays/ssh.host_keys/rootfs/etc/ssh/ssh*.pub.ww
	chmod 0600 $(DESTDIR)$(DATADIR)/warewulf/overlays/NetworkManager/rootfs/etc/NetworkManager/system-connections/ww4-managed.ww
	for o in $(HOSTOVERLAYS); do chmod 0750 $(DESTDIR)$(DATADIR)/warewulf/overlays/$$o/rootfs; done
	install -m 0755 wwctl $(DESTDIR)$(BINDIR)
	install -m 0644 include/firewalld/warewulf.xml $(DESTDIR)$(FIREWALLDDIR)
	install -m 0644 include/systemd/warewulfd.service $(DESTDIR)$(SYSTEMDDIR)
	install -m 0644 LICENSE.md $(DESTDIR)$(WWDOCDIR)
	test ! -f LICENSE_DEPENDENCIES.md || install -m 0644 LICENSE_DEPENDENCIES.md $(DESTDIR)$(WWDOCDIR)
	test ! -d third-party || find third-party -type f \
	    | while read -r f; do install -D -m 0644 "$$f" "$(DESTDIR)$(WWDOCDIR)/$$f" || exit 1; done
	install -m 0644 etc/bash_completion.d/wwctl $(DESTDIR)$(BASHCOMPDIR)/wwctl
	for f in docs/man/man1/*.1.gz; do install -m 0644 $$f $(DESTDIR)$(MANDIR)/man1/; done
	for f in docs/man/man5/*.5.gz; do install -m 0644 $$f $(DESTDIR)$(MANDIR)/man5/; done
	install -pd -m 0755 $(DESTDIR)$(DRACUTMODDIR)/90wwinit
	install -m 0644 dracut/modules.d/90wwinit/*.sh  dracut/modules.d/90wwinit/*.override $(DESTDIR)$(DRACUTMODDIR)/90wwinit

	# copy ifupdown to debian.interfaces for backwards compatibility with previous name
	cp -a $(DESTDIR)$(DATADIR)/warewulf/overlays/ifupdown $(DESTDIR)$(DATADIR)/warewulf/overlays/debian.interfaces

	install -d -m 0755 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient/rootfs/$(WWCLIENTDIR)
	cp -a $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient.aarch64
	cp -a $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient.x86_64
	install -m 0755 wwclient $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient/rootfs/$(WWCLIENTDIR)/wwclient
	install -m 0755 wwclient.x86_64 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient.x86_64/rootfs/$(WWCLIENTDIR)/wwclient
	install -m 0755 wwclient.aarch64 $(DESTDIR)$(DATADIR)/warewulf/overlays/wwclient.aarch64/rootfs/$(WWCLIENTDIR)/wwclient

.PHONY: install-sos
install-sos:
	install -D -m 0644 include/sos/warewulf.py $(DESTDIR)$(SOSPLUGINS)/warewulf.py

.PHONY: init
init:
	systemctl daemon-reload
	cp -r tftpboot/* $(WWTFTPDIR)/ipxe/
	restorecon -r $(WWTFTPDIR)

ifndef OFFLINE_BUILD
wwctl: vendor
wwclient: vendor
wwclient.x86_64: vendor
wwclient.aarch64: vendor
update_configuration: vendor
dist: vendor LICENSE_DEPENDENCIES.md third-party

lint: $(GOLANGCI_LINT)
deadcode: $(GOLANG_DEADCODE)
shellcheck: $(SHELLCHECK)

clean: cleanvendor
endif
