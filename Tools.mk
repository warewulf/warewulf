TOOLS_DIR := .tools
TOOLS_BIN := $(TOOLS_DIR)/bin

GO_TOOLS_BIN := $(addprefix $(TOOLS_BIN)/, $(notdir $(GO_TOOLS)))
GO_TOOLS_VENDOR := $(addprefix vendor/, $(GO_TOOLS))

# Go analyzers (golangci-lint, staticcheck) must be built with a Go at least as
# new as the one that builds the code they check, so they are built from source
# with the local toolchain and installed under a path naming both versions:
# changing either rebuilds them.
# Colons in the Go version (e.g. go1.27.5-X:nodwarf5 on Fedora) would be
# read as make rule separators in target paths, so replace them.
TOOLS_GO_VERSION := $(subst :,-,$(firstword $(shell go env GOVERSION)))

GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT := $(TOOLS_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)-$(TOOLS_GO_VERSION)/golangci-lint

GOLANG_DEADCODE := $(TOOLS_BIN)/deadcode

GOLANG_LICENSES_VERSION := v2.0.1
GOLANG_LICENSES := $(TOOLS_DIR)/go-licenses-$(GOLANG_LICENSES_VERSION)/go-licenses

STATICCHECK_VERSION := v0.8.2
GOLANG_STATICCHECK := $(TOOLS_DIR)/staticcheck-$(STATICCHECK_VERSION)-$(TOOLS_GO_VERSION)/staticcheck

SHELLCHECK_VERSION := v0.11.0
SHELLCHECK := $(TOOLS_DIR)/shellcheck-$(SHELLCHECK_VERSION)/shellcheck
SHELLCHECK_OS := $(shell uname -s | tr '[:upper:]' '[:lower:]')
SHELLCHECK_ARCH := $(shell uname -m)

$(TOOLS_DIR):
	mkdir -p $@

.PHONY: tools
tools: $(GO_TOOLS_BIN) $(GOLANGCI_LINT) $(SHELLCHECK)

$(GO_TOOLS_BIN):
	GOBIN="$(PWD)/$(TOOLS_BIN)" go install -mod=vendor $(GO_TOOLS)

$(GOLANGCI_LINT):
	GOBIN="$(PWD)/$(dir $@)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(GOLANG_DEADCODE):
	GOBIN="$(PWD)/$(TOOLS_BIN)" go install golang.org/x/tools/cmd/deadcode@v0.54.0

$(GOLANG_LICENSES):
	GOBIN="$(PWD)/$(dir $@)" go install github.com/google/go-licenses/v2@$(GOLANG_LICENSES_VERSION)

$(GOLANG_STATICCHECK):
	GOBIN="$(PWD)/$(dir $@)" go install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)

$(SHELLCHECK):
	mkdir -p $(dir $@)
	curl -qq -sSfL https://github.com/koalaman/shellcheck/releases/download/$(SHELLCHECK_VERSION)/shellcheck-$(SHELLCHECK_VERSION).$(SHELLCHECK_OS).$(SHELLCHECK_ARCH).tar.xz \
	    | tar -xJ -C $(dir $@) --strip-components=1 shellcheck-$(SHELLCHECK_VERSION)/shellcheck

.PHONY: cleantools
cleantools:
	rm -rf $(TOOLS_DIR)
