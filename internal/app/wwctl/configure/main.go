package configure

import (
	"os"

	"github.com/spf13/cobra"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/configure"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	var err error

	conf := warewulfconf.Get()
	if warewulfconf.Autodetected(conf) && warewulfconf.InitializedFromFile(conf) {
		if err = warewulfconf.PersistToFile(conf, warewulfconf.GetWarewulfConf(conf)); err != nil {
			wwlog.Warn("error when persisting auto-detected settings: %s", err)
		}
	}

	if allFunctions {
		if _, err = configure.TLS(false); err != nil {
			return err
		}

		err = configure.WAREWULFD()
		if err != nil {
			return err
		}

		err = configure.TFTP()
		if err != nil {
			return err
		}

		err = configure.DHCP()
		if err != nil {
			return err
		}

		err = configure.NFS()
		if err != nil {
			return err
		}

		err = configure.SSH(warewulfconf.Get().SSH.KeyTypes...)
		if err != nil {
			return err
		}

		err = configure.Hostfile()
		if err != nil {
			return err
		}

	} else {
		_ = cmd.Help()
		os.Exit(0)
	}

	return nil
}
