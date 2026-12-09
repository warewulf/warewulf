package check

import (
	"debug/elf"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/kernel"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// wwclientArchCheck reports nodes whose wwclient binary is built for a
// different CPU architecture than the kernel they boot. Such a node fails to
// run wwclient ("Exec format error") and nothing on the server says why.
// Nodes whose kernel or wwclient architecture cannot be read are skipped.
func wwclientArchCheck(conf *warewulfconf.WarewulfYaml, nodes []node.Node) []Finding {
	type mismatch struct{ overlay, clientArch, kernelArch string }
	var order []mismatch
	affected := map[mismatch][]string{}

	// Most nodes share an image and overlay lists, so read each kernel and
	// each overlay list's wwclient once. An empty arch means it can't be read.
	type kernelKey struct{ image, version string }
	kernelArchs := map[kernelKey]string{}
	type client struct{ overlay, arch string }
	clients := map[string]client{}

	for _, n := range nodes {
		key := kernelKey{image: n.ImageName}
		if n.Kernel != nil {
			key.version = n.Kernel.Version
		}
		kernelArch, cached := kernelArchs[key]
		if !cached {
			if k := kernel.FromNode(&n); k != nil {
				var err error
				if kernelArch, err = k.Arch(); err != nil {
					wwlog.Debug("skipping wwclient architecture check: kernel %s: %s", k.FullPath(), err)
				}
			}
			kernelArchs[key] = kernelArch
		}
		if kernelArch == "" {
			continue
		}
		seen := map[mismatch]bool{}
		for _, overlays := range [][]string{n.SystemOverlay, n.RuntimeOverlay} {
			overlaysKey := strings.Join(overlays, "\x00")
			c, cached := clients[overlaysKey]
			if !cached {
				if name, arch, ok := wwclientArch(conf, overlays); ok {
					c = client{name, arch}
				}
				clients[overlaysKey] = c
			}
			if c.arch == "" || c.arch == kernelArch {
				continue
			}
			m := mismatch{c.overlay, c.arch, kernelArch}
			if seen[m] {
				continue
			}
			seen[m] = true
			if _, ok := affected[m]; !ok {
				order = append(order, m)
			}
			affected[m] = append(affected[m], n.Id())
		}
	}

	var findings []Finding
	for _, m := range order {
		advice := fmt.Sprintf("provide a wwclient built for %s in an overlay instead of %s", m.kernelArch, m.overlay)
		if slices.Contains([]string{"x86_64", "aarch64"}, m.kernelArch) {
			advice = fmt.Sprintf("assign the wwclient.%s overlay instead of %s", m.kernelArch, m.overlay)
		}
		findings = append(findings, Finding{
			Severity: Error,
			Message: fmt.Sprintf("wwclient in overlay %s is %s, but the node's kernel is %s, so wwclient fails to run: %s",
				m.overlay, m.clientArch, m.kernelArch, advice),
			Nodes: affected[m],
		})
	}
	return findings
}

// wwclientArch returns the overlay that supplies the wwclient binary when
// overlays are applied in order (the last one that has it), and the
// binary's architecture. ok is false when no overlay has wwclient, or when
// the one that supplies it is not a readable ELF regular file.
func wwclientArch(conf *warewulfconf.WarewulfYaml, overlays []string) (name string, arch string, ok bool) {
	clientPath := path.Join(conf.Paths.WWClientdir, "wwclient")
	for i := len(overlays) - 1; i >= 0; i-- {
		o, err := overlay.Get(overlays[i])
		if err != nil {
			continue
		}
		file := o.File(clientPath)
		if file == "" {
			continue
		}
		info, err := os.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		// This overlay supplies wwclient even if it is not a regular file
		// (e.g. a symlink), so an earlier overlay's binary is not the one
		// the node gets.
		if err != nil || !info.Mode().IsRegular() {
			wwlog.Debug("skipping wwclient architecture check: %s: not a regular file", file)
			return "", "", false
		}
		f, err := elf.Open(file)
		if err != nil {
			wwlog.Debug("skipping wwclient architecture check: %s: %s", file, err)
			return "", "", false
		}
		defer func() { _ = f.Close() }()
		return overlays[i], kernel.ELFArch(f.Machine, f.Data), true
	}
	return "", "", false
}
