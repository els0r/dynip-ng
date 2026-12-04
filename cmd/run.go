package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/els0r/dynip-ng/pkg/cfg"
	"github.com/els0r/dynip-ng/pkg/listener"
	"github.com/els0r/dynip-ng/pkg/listener/state"
	"github.com/els0r/dynip-ng/pkg/update"
	"github.com/els0r/dynip-ng/pkg/version"
	"github.com/els0r/telemetry/logging"
	"github.com/spf13/cobra"
)

// runCmd represents the run command
var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run the IP update listener",
	Long: `Listens for changes on interface and updates it's configured receivers
attributes. For example the A record on Cloudflare.`,
	RunE: func(cmd *cobra.Command, args []string) error {

		// we quit on encountering SIGTERM or SIGINT
		ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGTERM, os.Interrupt)
		defer stop()

		// parse config
		config, err := cfg.ParseFile(cfgPath)
		if err != nil {
			return err
		}

		// initialize logger
		shutdown, err := initLogging(config.Logging)
		if err != nil {
			return err
		}
		defer shutdown()
		logger := logging.FromContext(ctx)

		if err := cfg.CheckPermissions(cfgPath); err != nil {
			logger.Warn("insecure config file permissions", "path", cfgPath, "error", err)
		}

		// create updaters
		var updaters []update.Updater
		dests := config.Destinations

		if dests.Cloudflare != nil {
			cu, err := update.NewCloudFlareUpdate(dests.Cloudflare)
			if err != nil {
				return err
			}
			updaters = append(updaters, cu)
			logger.Debug("initialized updater", "destination", cu.Name())
		}
		if dests.File != nil {
			fu, err := update.NewFileUpdate(dests.File)
			if err != nil {
				return err
			}
			updaters = append(updaters, fu)
			logger.Debug("initialized updater", "destination", fu.Name())
		}

		// prepare the state
		state, err := state.New(config.State)
		if err != nil {
			return fmt.Errorf("failed to create state: %s", err)
		}
		logger.Debug("initialized state tracking", "type", config.State.Type)

		// create listener
		var l *listener.Listener
		l, err = listener.New(config.Listen, state, updaters...)
		if err != nil {
			return fmt.Errorf("failed to create listener: %s", err)
		}

		// and run it until we receive an exit signal
		l.Run(ctx)
		return nil
	},
}

// initLogging sets up the program-wide logger from the logging configuration
func initLogging(c *cfg.LoggingConfig) (logging.ShutdownFunc, error) {
	ver := version.GitSHA
	if ver == "" {
		ver = "devel"
	}
	return logging.Init(
		logging.LevelFromString(c.Level),
		logging.Encoding(c.Encoding),
		logging.WithFileOutput(c.Output),
		logging.WithName("dynip-ng"),
		logging.WithVersion(ver),
	)
}

func init() {
	rootCmd.AddCommand(runCmd)
}
