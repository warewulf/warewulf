package delete

import (
	"fmt"
	"slices"

	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	var count int
	if slices.Contains(args, "default") {
		return fmt.Errorf("can't delete the `default` profile ")
	}

	nodeDB, err := node.New()
	if err != nil {
		return fmt.Errorf("failed to open node database: %w", err)
	}

	for _, name := range args {
		profile, ok := nodeDB.NodeProfiles[name]
		if !ok {
			wwlog.Warn("Profile not found: %s", name)
			continue
		}
		// Nested profiles are expanded before ~name takes effect, so a
		// negated profile can still supply settings from its parents.
		negated := func(list []string) bool {
			return (profile == nil || len(profile.Profiles) == 0) && slices.Contains(list, "~"+name)
		}
		nodes := slices.DeleteFunc(nodeDB.ListNodesUsingProfile(name), func(id string) bool {
			return negated(nodeDB.Nodes[id].Profiles)
		})
		profiles := slices.DeleteFunc(nodeDB.ListProfilesUsingProfile(name), func(id string) bool {
			return slices.Contains(args, id) || negated(nodeDB.NodeProfiles[id].Profiles)
		})
		if users := node.FormatReferences(nodes, profiles); users != "" {
			return fmt.Errorf("profile %q is in use by %s, cannot delete", name, users)
		}
		if err := nodeDB.DelProfile(name); err != nil {
			return err
		}
		count++
	}

	if count == 0 {
		return fmt.Errorf("no profiles found")
	}

	if SetYes {
		err := nodeDB.Persist()
		if err != nil {
			return fmt.Errorf("failed to persist nodedb: %w", err)
		}
	} else {
		prompt := promptui.Prompt{
			Label:     fmt.Sprintf("Are you sure you want to delete %d profile(s)", count),
			IsConfirm: true,
		}

		result, _ := prompt.Run()

		if result == "y" || result == "yes" {
			err := nodeDB.Persist()
			if err != nil {
				return fmt.Errorf("failed to persist nodedb: %w", err)
			}
		}
	}

	return nil
}
