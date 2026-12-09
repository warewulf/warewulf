package editor

import (
	"fmt"
	"os"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"golang.org/x/term"
)

// ValidateChanges checks the whole edit before it can modify the registry.
func ValidateChanges[T node.Node | node.Profile](kind string, edited, stored map[string]*T) error {
	for id, entry := range edited {
		if err := node.ValidateNumericFields(entry, stored[id]); err != nil {
			return fmt.Errorf("%s %q: %w", kind, id, err)
		}
	}
	return nil
}

// Retry lets an interactive user correct a validation error in the editor.
func Retry(err error) bool {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false
	}
	wwlog.Error("%v", err)
	return util.Confirm("Validation error: retry")
}
