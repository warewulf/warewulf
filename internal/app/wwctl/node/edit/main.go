package edit

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/editor"
	"github.com/warewulf/warewulf/internal/pkg/hostlist"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"gopkg.in/yaml.v3"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	if !node.CanWriteConfig() {
		return fmt.Errorf("can not write to config: exiting")
	}

	editorPath := os.Getenv("EDITOR")
	if editorPath == "" {
		editorPath = "/bin/vi"
	}
	wwlog.Debug("using editor: %s", editorPath)

	registry, regErr := node.New()
	if regErr != nil {
		return regErr
	}

	if len(args) == 0 {
		for nodeID := range registry.Nodes {
			args = append(args, nodeID)
		}
	} else {
		args = hostlist.Expand(args)
	}
	wwlog.Debug("node list: %v", args)

	tempFile, tempErr := os.CreateTemp(os.TempDir(), "ww4NodeEdit*.yaml")
	if tempErr != nil {
		return fmt.Errorf("could not create temp file: %s", tempErr)
	}
	defer func() { _ = os.Remove(tempFile.Name()) }()

	if !NoHeader {
		yamlTemplate := node.ConfToYaml(node.Node{}, nil)
		if _, err := tempFile.WriteString("#nodename:\n#  " + strings.Join(yamlTemplate, "\n#  ") + "\n"); err != nil {
			return err
		}
	}

	origNodes := make(map[string]*node.Node)
	for _, nodeID := range args {
		if n, ok := registry.Nodes[nodeID]; ok {
			origNodes[nodeID] = n
		}
	}

	if origYaml, err := util.EncodeYaml(origNodes); err != nil {
		return err
	} else if _, err := tempFile.Write(origYaml); err != nil {
		return err
	}

	if err := tempFile.Close(); err != nil {
		return err
	}
	original, err := os.ReadFile(tempFile.Name())
	if err != nil {
		return err
	}

	for {
		if err := util.ExecInteractive(editorPath, tempFile.Name()); err != nil {
			return fmt.Errorf("editor process exited with non-zero code: %w", err)
		}

		// Editors may replace the file on save. Read the path the editor wrote.
		editYaml, err := os.ReadFile(tempFile.Name())
		if err != nil {
			return err
		}
		if !bytes.Equal(original, editYaml) {
			wwlog.Debug("modified")
			editNodes := make(map[string]*node.Node)
			if err := yaml.Unmarshal(editYaml, &editNodes); err != nil {
				wwlog.Error("%v\n", err)
				if util.Confirm("Parse error: retry") {
					continue
				}
				return err
			}

			if err := editor.ValidateChanges("node", editNodes, registry.Nodes); err != nil {
				if editor.Retry(err) {
					continue
				}
				return err
			}

			var added, deleted, updated int
			for nodeID := range origNodes {
				if editNode, ok := editNodes[nodeID]; !ok || editNode == nil {
					wwlog.Verbose("delete node: %s", nodeID)
					delete(registry.Nodes, nodeID)
					deleted += 1
				}
			}
			for nodeID, edited := range editNodes {
				if edited == nil {
					continue
				}
				if _, ok := origNodes[nodeID]; !ok {
					wwlog.Verbose("add node: %s", nodeID)
					added += 1
					registry.Nodes[nodeID] = edited
				} else if equalYaml, err := util.EqualYaml(origNodes[nodeID], edited); err != nil {
					return err
				} else if !equalYaml {
					wwlog.Verbose("update node: %s", nodeID)
					updated += 1
					registry.Nodes[nodeID] = edited
				}
			}

			if util.Confirm(fmt.Sprintf("Are you sure you want to add %d, delete %d, and update %d nodes", added, deleted, updated)) {
				if err := registry.Persist(); err != nil {
					return err
				}

				if err := warewulfd.DaemonReload(); err != nil {
					return fmt.Errorf("failed to reload warewulf daemon: %w", err)
				}
			}
			break
		} else {
			wwlog.Verbose("No changes")
			break
		}
	}

	return nil
}
