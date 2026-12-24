package print

import (
	"fmt"

	"github.com/spf13/cobra"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"go.yaml.in/yaml/v4"
)

func CobraRunE(cmd *cobra.Command, args []string) (err error) {
	conf := warewulfconf.Get()
	buffer, err := yaml.Marshal(&conf)
	if err != nil {
		return
	}
	fmt.Println(string(buffer))
	return
}
