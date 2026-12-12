package wwctl

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/check"
	"github.com/warewulf/warewulf/internal/app/wwctl/clean"
	"github.com/warewulf/warewulf/internal/app/wwctl/configure"
	"github.com/warewulf/warewulf/internal/app/wwctl/decrypt"
	"github.com/warewulf/warewulf/internal/app/wwctl/encrypt"
	"github.com/warewulf/warewulf/internal/app/wwctl/genconf"
	"github.com/warewulf/warewulf/internal/app/wwctl/group"
	"github.com/warewulf/warewulf/internal/app/wwctl/image"
	"github.com/warewulf/warewulf/internal/app/wwctl/node"
	"github.com/warewulf/warewulf/internal/app/wwctl/overlay"
	"github.com/warewulf/warewulf/internal/app/wwctl/power"
	"github.com/warewulf/warewulf/internal/app/wwctl/profile"
	"github.com/warewulf/warewulf/internal/app/wwctl/server"
	"github.com/warewulf/warewulf/internal/app/wwctl/ssh"
	"github.com/warewulf/warewulf/internal/app/wwctl/upgrade"
	"github.com/warewulf/warewulf/internal/app/wwctl/version"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/help"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

var (
	rootCmd = &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "wwctl COMMAND [OPTIONS]",
		Short:                 "Warewulf Control",
		Long:                  "Control interface to the Warewulf Cluster Provisioning System.",
		PersistentPreRunE:     rootPersistentPreRunE,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
	}
	verboseArg      bool
	DebugFlag       bool
	LogLevel        int
	WarewulfConfArg string
	AllowEmptyConf  bool
)

func init() {
	rootCmd.CompletionOptions.HiddenDefaultCmd = true
	rootCmd.PersistentFlags().BoolVarP(&verboseArg, "verbose", "v", false, "Run with increased verbosity.")
	rootCmd.PersistentFlags().BoolVarP(&DebugFlag, "debug", "d", false, "Run with debugging messages enabled.")
	rootCmd.PersistentFlags().IntVar(&LogLevel, "loglevel", wwlog.INFO, "Set log level to given string")
	_ = rootCmd.PersistentFlags().MarkHidden("loglevel")
	rootCmd.PersistentFlags().StringVar(&WarewulfConfArg, "warewulfconf", "", "Set the warewulf configuration file")
	rootCmd.PersistentFlags().BoolVar(&AllowEmptyConf, "emptyconf", false, "Allow empty configuration")
	_ = rootCmd.PersistentFlags().MarkHidden("emptyconf")
	rootCmd.SetUsageTemplate(help.UsageTemplate)
	rootCmd.SetHelpTemplate(help.HelpTemplate)
	rootCmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		printUsageError(cmd, err)
		return usageError{err}
	})
	rootCmd.AddCommand(overlay.GetCommand())
	rootCmd.AddCommand(image.GetCommand())
	rootCmd.AddCommand(node.GetCommand())
	rootCmd.AddCommand(group.GetCommand())
	rootCmd.AddCommand(power.GetCommand())
	rootCmd.AddCommand(profile.GetCommand())
	rootCmd.AddCommand(configure.GetCommand())
	rootCmd.AddCommand(server.GetCommand())
	rootCmd.AddCommand(version.GetCommand())
	rootCmd.AddCommand(ssh.GetCommand())
	rootCmd.AddCommand(genconf.GetCommand())
	rootCmd.AddCommand(clean.GetCommand())
	rootCmd.AddCommand(check.GetCommand())
	rootCmd.AddCommand(upgrade.GetCommand())
	rootCmd.AddCommand(encrypt.GetCommand())
	rootCmd.AddCommand(decrypt.GetCommand())

	wrapArgs(rootCmd)
}

// GetRootCommand returns the root cobra.Command for the application.
func GetRootCommand() *cobra.Command {
	return rootCmd
}

// printUsageError prints the error, the command's use line, and a pointer to
// --help. Argument and flag errors use it instead of the full usage block.
func printUsageError(cmd *cobra.Command, err error) {
	w := cmd.OutOrStderr()
	_, _ = fmt.Fprintf(w, "%s\n", err)
	_, _ = fmt.Fprintf(w, "Usage: %s\n", cmd.UseLine())
	_, _ = fmt.Fprintf(w, "Run '%s --help' for more information.\n", cmd.CommandPath())
}

// usageError marks an argument or flag error whose short usage was already
// printed.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// IsUsageError reports whether err is an argument or flag error whose short
// usage has already been printed.
func IsUsageError(err error) bool {
	var target usageError
	return errors.As(err, &target)
}

// wrapArgs makes argument validation errors print the short usage. Flag errors
// are handled by the root's flag error function.
func wrapArgs(cmd *cobra.Command) {
	if cmd.Args != nil {
		validate := cmd.Args
		cmd.Args = func(c *cobra.Command, args []string) error {
			err := validate(c, args)
			if err != nil {
				printUsageError(c, err)
				return usageError{err}
			}
			return nil
		}
	}
	for _, child := range cmd.Commands() {
		wrapArgs(child)
	}
}

func rootPersistentPreRunE(cmd *cobra.Command, args []string) (err error) {
	if DebugFlag {
		wwlog.SetLogLevel(wwlog.DEBUG)
	} else if verboseArg {
		wwlog.SetLogLevel(wwlog.VERBOSE)
	} else {
		wwlog.SetLogLevel(wwlog.INFO)
	}
	if LogLevel != wwlog.INFO {
		wwlog.SetLogLevel(LogLevel)
	}

	if WarewulfConfArg != "" {
		warewulfconf.ConfigFile = WarewulfConfArg
	} else if os.Getenv("WAREWULFCONF") != "" {
		warewulfconf.ConfigFile = os.Getenv("WAREWULFCONF")
	}

	conf := warewulfconf.Get()
	if !AllowEmptyConf && !conf.InitializedFromFile() {
		if err = conf.Read(warewulfconf.ConfigFile, true); err != nil {
			wwlog.Error("error reading config file: %s", err)
			return
		}
		if cmd.CommandPath() != "wwctl upgrade config" {
			conf.Warewulf.WarnDeprecated()
		}
	}
	return
}
