package flags

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// AddContainer adds the deprecated --container (-C) alias for --image.
func AddContainer(cmd *cobra.Command) {
	addAlias(cmd, "container", "C", "image")
}

// ValidateImage checks an explicit image assignment before it is saved.
func ValidateImage(cmd *cobra.Command, name string) error {
	if cmd.Flags().Changed("image") && name != "" && !node.IsUnsetValue(name) && !image.ValidSource(name) {
		return fmt.Errorf("image %q does not exist", name)
	}
	return nil
}

// NewReferenceChecker warns once per command about each missing profile or
// overlay added to a local list. Compare values after Flatten handles UNSET.
func NewReferenceChecker(cmd *cobra.Command, db *node.NodesYaml) func(before, after *node.Profile) {
	type reference struct{ kind, name string }
	checked := make(map[reference]bool)
	check := func(kind string, before, after []string) {
		for _, name := range after {
			ref := reference{kind, name}
			if checked[ref] || !node.HasReference(after, name) || node.HasReference(before, name) {
				continue
			}
			checked[ref] = true
			if kind == "profile" {
				if _, ok := db.NodeProfiles[name]; !ok {
					wwlog.Warn("profile %q does not exist", name)
				}
			} else if _, err := overlay.Get(name); errors.Is(err, overlay.ErrDoesNotExist) {
				wwlog.Warn("%s overlay %q does not exist", kind, name)
			} else if err != nil {
				wwlog.Warn("%s overlay %q: %v", kind, name, err)
			}
		}
	}
	return func(before, after *node.Profile) {
		if cmd.Flags().Changed("profile") {
			check("profile", before.Profiles, after.Profiles)
		}
		if cmd.Flags().Changed("system-overlays") {
			check("system", before.SystemOverlay, after.SystemOverlay)
		}
		if cmd.Flags().Changed("runtime-overlays") {
			check("runtime", before.RuntimeOverlay, after.RuntimeOverlay)
		}
	}
}

// AddWwinit adds the deprecated --wwinit alias for --system-overlays.
func AddWwinit(cmd *cobra.Command) {
	addAlias(cmd, "wwinit", "", "system-overlays")
}

// AddRuntime adds the deprecated --runtime alias for --runtime-overlays.
func AddRuntime(cmd *cobra.Command) {
	addAlias(cmd, "runtime", "", "runtime-overlays")
}

// addAlias adds a hidden, deprecated flag that sets the flag named target.
// Setting the alias marks target as changed, so commands that only apply
// changed flags (e.g., via node.UpdateFrom) honor the alias.
func addAlias(cmd *cobra.Command, name, shorthand, target string) {
	cmd.Flags().VarP(&aliasValue{cmd: cmd, target: target}, name, shorthand, "alias for --"+target)
	cmd.Flags().Lookup(name).Hidden = true
	if err := cmd.Flags().MarkDeprecated(name, "use --"+target+" instead"); err != nil {
		panic(err)
	}
}

// aliasValue is the flag value of an alias. It forwards to the target flag,
// which may be registered as a persistent flag and so is only merged into
// cmd.Flags() when the command parses its arguments.
type aliasValue struct {
	cmd    *cobra.Command
	target string
}

func (a *aliasValue) Set(value string) error {
	if a.cmd.Flags().Lookup(a.target) != nil {
		return a.cmd.Flags().Set(a.target, value)
	}
	return a.cmd.PersistentFlags().Set(a.target, value)
}

func (a *aliasValue) String() string {
	if f := a.cmd.Flags().Lookup(a.target); f != nil {
		return f.Value.String()
	}
	if f := a.cmd.PersistentFlags().Lookup(a.target); f != nil {
		return f.Value.String()
	}
	return ""
}

func (a *aliasValue) Type() string {
	if f := a.cmd.Flags().Lookup(a.target); f != nil {
		return f.Value.Type()
	}
	if f := a.cmd.PersistentFlags().Lookup(a.target); f != nil {
		return f.Value.Type()
	}
	return "string"
}
