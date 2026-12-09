package check

import (
	"debug/elf"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"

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

	for _, n := range nodes {
		k := kernel.FromNode(&n)
		if k == nil {
			continue
		}
		kernelArch, err := k.Arch()
		if err != nil {
			wwlog.Debug("skipping wwclient architecture check for node %s: kernel %s: %s", n.Id(), k.FullPath(), err)
			continue
		}
		seen := map[mismatch]bool{}
		for _, overlays := range [][]string{n.SystemOverlay, n.RuntimeOverlay} {
			name, clientArch, ok := wwclientArch(conf, overlays)
			if !ok || clientArch == kernelArch {
				continue
			}
			m := mismatch{name, clientArch, kernelArch}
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
