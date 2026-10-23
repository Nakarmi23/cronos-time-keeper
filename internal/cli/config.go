package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

func (a *app) newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and change preferences in the config file",
		Long: fmt.Sprintf("Read and change preferences in the config file.\n\n"+
			"Settings only fill in defaults for new items; changing one never changes existing data.\n\n"+
			"Keys: %s", strings.Join(config.Keys(), ", ")),
		// The config file is all these commands touch, so skip opening the database.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.AddCommand(a.newConfigGetCmd(), a.newConfigSetCmd())
	return cmd
}

func (a *app) newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <key>",
		Short:   "Print a setting's value (empty when unset)",
		Example: "  cronos config get default_currency",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.env.ConfigPath)
			if err != nil {
				return err
			}
			v, err := cfg.Get(args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), v)
			return err
		},
	}
}

func (a *app) newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set <key> <value>",
		Short:   "Change a setting, creating the config file if needed",
		Example: "  cronos config set default_currency NPR",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.env.ConfigPath)
			if err != nil {
				return err
			}
			if err := cfg.Set(args[0], args[1]); err != nil {
				return err
			}
			return config.Save(a.env.ConfigPath, cfg)
		},
	}
}
