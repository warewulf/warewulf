package edit

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/editor"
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
		for profileID := range registry.NodeProfiles {
			args = append(args, profileID)
		}
	}
	wwlog.Debug("profile list: %v", args)

	tempFile, tempErr := os.CreateTemp(os.TempDir(), "ww4ProfileEdit*.yaml")
	if tempErr != nil {
		return fmt.Errorf("could not create temp file: %s", tempErr)
	}
	defer func() { _ = os.Remove(tempFile.Name()) }()

	if !NoHeader {
		yamlTemplate := node.ConfToYaml(node.Profile{}, nil)
		if _, err := tempFile.WriteString("#profilename:\n#  " + strings.Join(yamlTemplate, "\n#  ") + "\n"); err != nil {
			return err
		}
	}

	origProfiles := make(map[string]*node.Profile)
	for _, profileID := range args {
		if n, ok := registry.NodeProfiles[profileID]; ok {
			origProfiles[profileID] = n
		}
	}

	if origYaml, err := util.EncodeYaml(origProfiles); err != nil {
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
			editProfiles := make(map[string]*node.Profile)
			if err := yaml.Unmarshal(editYaml, &editProfiles); err != nil {
				wwlog.Error("%v\n", err)
				if util.Confirm("Parse error: retry") {
					continue
				}
				return err
			}

			if err := editor.ValidateChanges("profile", editProfiles, registry.NodeProfiles); err != nil {
				if editor.Retry(err) {
					continue
				}
				return err
			}

			var added, deleted, updated int
			for profileID := range origProfiles {
				if editProfile, ok := editProfiles[profileID]; !ok || editProfile == nil {
					wwlog.Verbose("delete profile: %s", profileID)
					delete(registry.NodeProfiles, profileID)
					deleted += 1
				}
			}
			for profileID, edited := range editProfiles {
				if edited == nil {
					continue
				}
				if _, ok := origProfiles[profileID]; !ok {
					wwlog.Verbose("add profile: %s", profileID)
					added += 1
					registry.NodeProfiles[profileID] = edited
				} else if equalYaml, err := util.EqualYaml(origProfiles[profileID], edited); err != nil {
					return err
				} else if !equalYaml {
					wwlog.Verbose("update profile: %s", profileID)
					updated += 1
					registry.NodeProfiles[profileID] = edited
				}
			}

			if util.Confirm(fmt.Sprintf("Are you sure you want to add %d, delete %d, and update %d profiles", added, deleted, updated)) {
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
