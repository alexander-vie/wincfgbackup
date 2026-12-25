// Command cfgbackup sichert die Nutzerkonfiguration eines Windows-Rechners:
// Registry-Zweige als .reg-Dateien, dazu Installationslisten für Programme.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"cfgbackup/internal/backup"
	"cfgbackup/internal/capture"
	"cfgbackup/internal/mapping"
)

// version wird beim Release überschrieben (-ldflags "-X main.version=…").
var version = "0.1.0-dev"

func main() {
	if err := newRoot().Execute(); err != nil {
		// Cobra schweigt bei Fehlern (SilenceErrors), damit die Meldung hier
		// einmal und ohne doppelte Usage-Ausgabe landet.
		fmt.Fprintln(os.Stderr, "cfgbackup:", err)
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "cfgbackup",
		Short: "Backs up the user configuration of this computer",
		Long: `cfgbackup collects in a single run what is needed to restore the
user configuration:

  * HKEY_CURRENT_USER as .reg files, grouped by vendor
  * a winget bundle file for automatically installable programs
  * a Markdown list with download links for the manual remainder

Files and save games are deliberately not part of it — that is what the
file backup is for. System components (Windows apps, runtimes, redistributables,
drivers) are sorted out and the reasons are given in the report.

The result is a directory that can be dropped directly into an existing
file backup.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.SetVersionTemplate("cfgbackup {{.Version}}\n")
	root.AddCommand(newExport())
	return root
}

type exportFlags struct {
	out         string
	noRegistry  bool
	noApps      bool
	onlyMatched bool
}

func newExport() *cobra.Command {
	var f exportFlags
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export the configuration into a directory",
		Long: `Captures the software inventory and writes registry groups and program lists.

Example:
  cfgbackup export --out D:\Backup\cfg\DASOMEN

Without --out, ./config-backup is created. The directory is treated as a
snapshot: the subdirectories managed by cfgbackup are replaced.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if f.noRegistry && f.noApps {
				return fmt.Errorf("--no-registry and --no-apps together yield nothing")
			}
			out, err := filepath.Abs(f.out)
			if err != nil {
				return err
			}

			installed, warnings, err := capture.CaptureApps()
			if err != nil {
				return fmt.Errorf("capture software inventory: %w", err)
			}
			table, err := mapping.Load()
			if err != nil {
				return fmt.Errorf("load mapping table: %w", err)
			}

			computer := os.Getenv("COMPUTERNAME")
			if computer == "" {
				computer = "unknown"
			}

			res, err := backup.Run(backup.Options{
				Out:                 out,
				DoRegistry:          !f.noRegistry,
				DoApps:              !f.noApps,
				OnlyMatchedRegistry: f.onlyMatched,
				Installed:           installed,
				Table:               table,
				Computer:            computer,
				Version:             version,
				Now:                 time.Now(),
				Warnings:            warnings,
			})
			if err != nil {
				return err
			}

			writeSummary(cmd, out, computer, res)
			return nil
		},
	}
	cmd.Flags().StringVarP(&f.out, "out", "o", "config-backup", "target directory of the backup")
	cmd.Flags().BoolVar(&f.noRegistry, "no-registry", false, "skip the registry export")
	cmd.Flags().BoolVar(&f.noApps, "no-apps", false, "skip the program lists")
	cmd.Flags().BoolVar(&f.onlyMatched, "only-installed", false, "skip registry groups without a detected program")
	return cmd
}

func writeSummary(cmd *cobra.Command, out, computer string, res *backup.Result) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "Config backup: %s -> %s\n", computer, out)
	fmt.Fprintf(w, "  Programs:   %d user applications, %d system components skipped\n",
		res.Apps.Kept, res.Apps.Skipped)
	if res.Apps.Kept > 0 {
		fmt.Fprintf(w, "              winget %d · Store %d · Steam %d · manual %d · no source %d\n",
			res.Apps.Winget, res.Apps.Store, res.Apps.Steam, res.Apps.Manual, res.Apps.Unknown)
	}
	if len(res.Registry.Groups) > 0 {
		fmt.Fprintf(w, "  Registry:   %d groups, %d keys, %d values (%s), %d matched to a program\n",
			len(res.Registry.Groups), res.Registry.TotalKeys, res.Registry.TotalVals,
			humanBytes(res.Registry.TotalSize), res.Registry.Matched)
	}
	fmt.Fprintf(w, "  Files:      %d (checksums in checksums.sha256)\n", res.FileCount)

	if len(res.Warnings) > 0 {
		fmt.Fprintf(w, "\n  %d warning(s):\n", len(res.Warnings))
		for i, warn := range res.Warnings {
			if i >= 8 {
				fmt.Fprintf(w, "    … more in report.md\n")
				break
			}
			fmt.Fprintf(w, "    ! %s\n", strings.TrimSpace(warn))
		}
	}

	fmt.Fprintf(w, "\n  Report: %s\n", filepath.Join(out, "report.md"))
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
