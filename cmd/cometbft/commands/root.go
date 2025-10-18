package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	cfg "github.com/cometbft/cometbft/config"
	"github.com/cometbft/cometbft/libs/cli"
	cmtflags "github.com/cometbft/cometbft/libs/cli/flags"
	"github.com/cometbft/cometbft/libs/log"
	cmtos "github.com/cometbft/cometbft/libs/os"
)

var (
	config = cfg.DefaultConfig()
	logger = log.NewTMLogger(log.NewSyncWriter(os.Stdout))
)

func init() {
	registerFlagsRootCmd(RootCmd)
}

func registerFlagsRootCmd(cmd *cobra.Command) {
	cmd.PersistentFlags().String("log_level", config.LogLevel, "log level")

	// Experimental memlog toggle only; tuning lives in config [instrumentation] section.
	cmd.PersistentFlags().Bool("memlog", false, "use in-memory compressing logger (experimental)")
	_ = viper.BindPFlag("log_level", cmd.PersistentFlags().Lookup("log_level"))
	_ = viper.BindPFlag("memlog", cmd.PersistentFlags().Lookup("memlog"))
}

// ParseConfig retrieves the default environment configuration,
// sets up the CometBFT root and ensures that the root exists
func ParseConfig(cmd *cobra.Command) (*cfg.Config, error) {
	conf := cfg.DefaultConfig()
	err := viper.Unmarshal(conf)
	if err != nil {
		return nil, err
	}

	var home string
	if os.Getenv("CMTHOME") != "" {
		home = os.Getenv("CMTHOME")
	} else if os.Getenv("TMHOME") != "" {
		// XXX: Deprecated.
		home = os.Getenv("TMHOME")
		logger.Error("Deprecated environment variable TMHOME identified. CMTHOME should be used instead.")
	} else {
		home, err = cmd.Flags().GetString(cli.HomeFlag)
		if err != nil {
			return nil, err
		}
	}

	conf.RootDir = home

	conf.SetRoot(conf.RootDir)
	cfg.EnsureRoot(conf.RootDir)
	if err := conf.ValidateBasic(); err != nil {
		return nil, fmt.Errorf("error in config file: %v", err)
	}
	if warnings := conf.CheckDeprecated(); len(warnings) > 0 {
		for _, warning := range warnings {
			logger.Info("deprecated usage found in configuration file", "usage", warning)
		}
	}
	return conf, nil
}

// RootCmd is the root command for CometBFT core.
var RootCmd = &cobra.Command{
	Use:   "cometbft",
	Short: "BFT state machine replication for applications in any programming languages",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) (err error) {
		if cmd.Name() == VersionCmd.Name() {
			return nil
		}

		config, err = ParseConfig(cmd)
		if err != nil {
			return err
		}

		// Select logger.
		useMemlog := viper.GetBool("memlog") || (config.MemLogger != nil && config.MemLogger.Enabled)
		if useMemlog {
			// Build MemLoggerConfig from [memlogger] section.
			msec := config.MemLogger
			mcfg := log.MemLoggerConfig{
				Interval:             msec.Interval,
				MaxUncompressedBytes: msec.MaxBytes,
				MaxChunks:            msec.MaxChunks,
				DropOldest:           msec.DropOldest,
			}
			if msec.GzipLevel >= 0 {
				mcfg.GzipLevel = msec.GzipLevel
			}
			// Resolve output directory.
			outDir := msec.Dir
			if outDir == "" {
				outDir = filepath.Join(config.RootDir)
			} else if !filepath.IsAbs(outDir) {
				outDir = filepath.Join(config.RootDir, outDir)
			}
			if err := cmtos.EnsureDir(outDir, 0o700); err != nil {
				return fmt.Errorf("ensure memlog dir: %w", err)
			}
			mcfg.OutputDir = outDir
			logger = log.NewMemLogger(mcfg)
		} else if config.LogFormat == cfg.LogFormatJSON {
			logger = log.NewTMJSONLogger(log.NewSyncWriter(os.Stdout))
		}

		logger, err = cmtflags.ParseLogLevel(config.LogLevel, logger, cfg.DefaultLogLevel)
		if err != nil {
			return err
		}

		if viper.GetBool(cli.TraceFlag) {
			logger = log.NewTracingLogger(logger)
		}

		logger = logger.With("module", "main")
		return nil
	},
	PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
		// Ensure the logger flushes any buffered data on command exit.
		if logger != nil {
			// Close first to finish background workers.
			_ = logger.Close()
			if err := logger.Flush(); err != nil {
				// Use stderr to avoid recursive logging during shutdown.
				fmt.Fprintln(os.Stderr, "memlog flush:", err)
				return err
			}
		}
		return nil
	},
}
