package edit

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/hostlist"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// confirm asks the user a yes-or-no question. Tests replace it.
var confirm = util.Confirm

func CobraRunE(cmd *cobra.Command, args []string) error {
	if !node.CanWriteConfig() {
		return fmt.Errorf("can not write to config: exiting")
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "/bin/vi"
	}
	wwlog.Debug("using editor: %s", editor)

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
		return fmt.Errorf("could not create temp file: %w", tempErr)
	}
	keepTempFile := false
	defer func() {
		if !keepTempFile {
			_ = os.Remove(tempFile.Name())
		}
	}()

	origNodes := make(map[string]*node.Node)
	for _, nodeID := range args {
		if n, ok := registry.Nodes[nodeID]; ok {
			origNodes[nodeID] = n
		}
	}

	origYaml, hasComments, err := registry.EditYaml("nodes", origNodes)
	if err != nil {
		return err
	}
	// Without comments to keep, comments are discarded unless the user
	// deletes the discard-comments line, and the field template is shown.
	if !hasComments {
		var template []string
		if !NoHeader {
			template = node.ConfToYaml(node.Node{}, nil)
		}
		if _, err := tempFile.WriteString(node.EditHeader("nodename", template)); err != nil {
			return err
		}
	}
	if _, err := tempFile.Write(origYaml); err != nil {
		return err
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("could not close temp file: %w", err)
	}

	sum1, sumErr := util.HashFilePath(tempFile.Name())
	if sumErr != nil {
		return sumErr
	}
	wwlog.Debug("original hash: %s", sum1)

	for {
		if err := util.ExecInteractive(editor, tempFile.Name()); err != nil {
			return fmt.Errorf("editor process exited with non-zero code: %w", err)
		}

		sum2, sumErr := util.HashFilePath(tempFile.Name())
		if sumErr != nil {
			return sumErr
		}
		wwlog.Debug("edited hash: %s", sum2)

		if sum1 != sum2 {
			wwlog.Debug("modified")

			editYaml, err := os.ReadFile(tempFile.Name())
			if err != nil {
				return err
			}
			editNodes := make(map[string]*node.Node)
			editDoc, err := node.DecodeEditYaml(editYaml, &editNodes)
			if err != nil {
				wwlog.Error("%v\n", err)
				if confirm("Parse error: retry") {
					continue
				} else {
					break
				}
			}

			var added, deleted, updated int
			for nodeID := range origNodes {
				if editNode, ok := editNodes[nodeID]; !ok || editNode == nil {
					wwlog.Verbose("delete node: %s", nodeID)
					delete(registry.Nodes, nodeID)
					deleted += 1
				}
			}
			for nodeID := range editNodes {
				if _, ok := origNodes[nodeID]; !ok {
					wwlog.Verbose("add node: %s", nodeID)
					added += 1
					registry.Nodes[nodeID] = editNodes[nodeID]
				} else if equalYaml, err := util.EqualYaml(origNodes[nodeID], editNodes[nodeID]); err != nil {
					return err
				} else if !equalYaml {
					wwlog.Verbose("update node: %s", nodeID)
					updated += 1
					registry.Nodes[nodeID] = editNodes[nodeID]
				}
			}

			ids := make([]string, 0, len(origNodes))
			for id := range origNodes {
				ids = append(ids, id)
			}
			prompt := fmt.Sprintf("Are you sure you want to add %d, delete %d, and update %d nodes", added, deleted, updated)
			if removed := registry.CommentsRemoved("nodes", ids, editDoc); removed > 0 {
				prompt += fmt.Sprintf(", removing all comments from %d nodes", removed)
			}
			if confirm(prompt) {
				registry.SetEditComments("nodes", ids, editDoc)
				if err := registry.Persist(); err != nil {
					keepTempFile = true
					return fmt.Errorf("unable to save node changes (edits kept in %s): %w", tempFile.Name(), err)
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
