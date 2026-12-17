package imprt

import (
	"bytes"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"gopkg.in/yaml.v3"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	data, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("could not read import file: %w", err)
	}
	var imported map[string]*node.Node
	if err := yaml.Unmarshal(data, &imported); err != nil {
		return fmt.Errorf("could not parse import file: %w", err)
	}
	if setYes {
		return importNodes(imported, nil)
	}
	return importNodes(imported, util.Confirm)
}

func importNodes(imported map[string]*node.Node, confirm func(string) bool) error {
	path := config.Get().Paths.NodesConf()
	original, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("could not open NodeDB: %w", err)
	}
	nodeDB, err := node.Parse(original)
	if err != nil {
		return fmt.Errorf("could not parse NodeDB: %w", err)
	}
	for name, n := range imported {
		if n == nil {
			return fmt.Errorf("node %q: missing definition", name)
		}
		if err := node.ValidateNumericFields(n, nodeDB.Nodes[name]); err != nil {
			return fmt.Errorf("node %q: %w", name, err)
		}
	}

	if confirm != nil {
		if !confirm(fmt.Sprintf("Are you sure you want to modify %d nodes", len(imported))) {
			return nil
		}
		// Persist rewrites the whole file. Preserve edits made while the
		// user was deciding whether to apply this import.
		current, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("could not reread NodeDB: %w", err)
		}
		if !bytes.Equal(current, original) {
			return fmt.Errorf("%s changed during confirmation, retry the import", path)
		}
	}

	for name, n := range imported {
		if _, found := nodeDB.Nodes[name]; !found {
			if _, err := nodeDB.AddNode(name); err != nil {
				return fmt.Errorf("couldn't add node %q: %w", name, err)
			}
		}
		if err := nodeDB.SetNode(name, *n); err != nil {
			return fmt.Errorf("couldn't set node %q: %w", name, err)
		}
	}
	if err := nodeDB.PersistToFile(path); err != nil {
		return fmt.Errorf("failed to persist nodedb: %w", err)
	}
	return warewulfd.DaemonReload()
}
