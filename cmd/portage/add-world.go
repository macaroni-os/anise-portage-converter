/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package cmd_portage

import (
	"fmt"
	"os"

	"github.com/macaroni-os/anise-portage-converter/pkg/portage"

	. "github.com/macaroni-os/anise/pkg/config"
	. "github.com/macaroni-os/anise/pkg/logger"

	"github.com/spf13/cobra"
)

func NewPortageAddWorldCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "add-world [package1] ... [packageN]",
		Aliases: []string{"aw"},
		Short:   "Add one or more packages to world.",
		Long: `Add one or more packages to Portage world file.

Add a package with category and name:
$> anise-portage-converter portage add-world cat/foo

Add a package with slot (when != 0):
$> anise-portage-converter portage aw cat/foo:2

Add a package with repository:
$> anise-portage-converter portage aw cat/foo::core-kit

Add a package with slot and repository:
$> anise-portage-converter portage aw cat/foo:2::core-kit

Add all the packages installed (available in /var/db/pkg):
$> anise-portage-converter portage aw --all

NOTE: The command automatically avoid to add duplicate.`,
		PreRun: func(cmd *cobra.Command, args []string) {
			all, _ := cmd.Flags().GetBool("all")
			if len(args) == 0 && !all {
				fmt.Println("At least one package is needed.")
				os.Exit(1)
			}
		},
		Run: func(cmd *cobra.Command, args []string) {
			debug, _ := cmd.Flags().GetBool("debug")
			all, _ := cmd.Flags().GetBool("all")

			if debug {
				AniseCfg.GetGeneral().Debug = debug
			}

			packages := []string{}
			var err error

			// Read the existing world file. With --all the world file
			// could be not present.
			_, err = os.Stat(portage.Worldfile)
			if err == nil || !all {
				packages, err = portage.GetWorldPackages("")
				if err != nil {
					Fatal(err)
				}
			}

			if all {
				installed, err := portage.GetInstalledPackages("")
				if err != nil {
					Fatal(err)
				}
				args = append(args, installed...)
			}

			packages, err = portage.CleanupWorldPackages(
				append(packages, args...),
			)
			if err != nil {
				Fatal(err)
			}

			err = portage.WriteWorldPackages("", packages)
			if err != nil {
				Fatal(err)
			}

			Info(":panda: All done!")
		},
	}

	cmd.Flags().Bool("all", false, "Add all the installed packages (/var/db/pkg).")

	return cmd
}
