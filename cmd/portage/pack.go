/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package cmd_portage

import (
	"fmt"
	"os"

	"github.com/macaroni-os/anise-portage-converter/pkg/portage"

	gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
	. "github.com/macaroni-os/anise/pkg/config"
	. "github.com/macaroni-os/anise/pkg/logger"

	"github.com/spf13/cobra"
)

func NewPortagePackCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pack [package1] ... [packageN]",
		Short: "Copy files and metadata of installed packages to a directory.",
		Long: `Copy the files and/or the Portage metadata of one or more installed
packages to a directory. Used inside the anise build specs to create
the package from the Portage packages.

Copy the files of a package:
$> anise-portage-converter portage pack --dir /portage cat/foo

Copy files and metadata of a package with slot (when != 0):
$> anise-portage-converter portage pack --dir /portage -m cat/foo:2

Copy only the metadata of a specific version:
$> anise-portage-converter portage pack --dir /portage -m -f=false =cat/foo-1.0

Copy the files with the old process based on quickpkg:
$> anise-portage-converter portage pack --dir /portage --quickpkg cat/foo

Generate the Portage metadata (/var/db/pkg) of a package built from scratch
using the files of the anise extra metadata and/or a list of files:
$> anise-portage-converter portage pack --dir /portage --from-scratch \
     --anise-metadata foo.extra-metadata.json.zstd --files-from files.txt \
     =cat/foo-1.0:2

NOTE: Without version is used the installed version. If there are
      multiple slots installed and the slot is not defined is used
      the slot 0.
      With --from-scratch the metadata are always generated and the
      version of the package is mandatory.`,
		PreRun: func(cmd *cobra.Command, args []string) {
			if len(args) == 0 {
				fmt.Println("At least one package is needed.")
				os.Exit(1)
			}

			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				fmt.Println("Missing target dir.")
				os.Exit(1)
			}

			fromScratch, _ := cmd.Flags().GetBool("from-scratch")
			quickpkg, _ := cmd.Flags().GetBool("quickpkg")
			filesFrom, _ := cmd.Flags().GetString("files-from")
			aniseMeta, _ := cmd.Flags().GetString("anise-metadata")
			if fromScratch {
				if len(args) != 1 {
					fmt.Println("With --from-scratch only one package is supported.")
					os.Exit(1)
				}
				if quickpkg {
					fmt.Println("The flags --from-scratch and --quickpkg are not compatible.")
					os.Exit(1)
				}
				if filesFrom == "" && aniseMeta == "" {
					fmt.Println("With --from-scratch --files-from and/or --anise-metadata are needed.")
					os.Exit(1)
				}
			}
		},
		Run: func(cmd *cobra.Command, args []string) {
			debug, _ := cmd.Flags().GetBool("debug")
			dir, _ := cmd.Flags().GetString("dir")
			rootfs, _ := cmd.Flags().GetString("rootfs")
			extractMeta, _ := cmd.Flags().GetBool("extract-meta")
			extractFiles, _ := cmd.Flags().GetBool("extract-files")
			ignoreErrors, _ := cmd.Flags().GetBool("ignore-errors")
			quickpkg, _ := cmd.Flags().GetBool("quickpkg")
			pkgdir, _ := cmd.Flags().GetString("pkgdir")
			fromScratch, _ := cmd.Flags().GetBool("from-scratch")
			filesFrom, _ := cmd.Flags().GetString("files-from")
			aniseMeta, _ := cmd.Flags().GetString("anise-metadata")
			counter, _ := cmd.Flags().GetInt64("counter")

			if debug {
				AniseCfg.GetGeneral().Debug = debug
			}

			opts := &gentoo.PortageUseParseOpts{
				UseFilters:      []string{},
				Categories:      []string{},
				Packages:        []string{},
				WithEnvironment: true,
			}

			for _, pkg := range args {
				var meta *gentoo.PortageMetaData
				var err error

				if fromScratch {
					files := []string{}
					md5s := make(map[string]string, 0)

					if aniseMeta != "" {
						extraMeta, err := portage.ReadAniseExtraMetadata(aniseMeta)
						if err != nil {
							Fatal(err)
						}
						files, md5s = portage.FilesFromExtraMetadata(extraMeta)
					}

					if filesFrom != "" {
						list, err := portage.ReadFilesList(filesFrom)
						if err != nil {
							Fatal(err)
						}
						files = append(files, list...)
					}

					meta, err = portage.GeneratePackageMetadata(pkg, rootfs, files, md5s)
					extractMeta = true
				} else {
					meta, err = portage.GetInstalledPackage(rootfs, pkg)
				}
				if err != nil {
					Fatal(err)
				}

				InfoC(fmt.Sprintf(":package: [%s] Packing %s-%s...",
					pkg, meta.GetPackageName(), meta.GetPVR()))

				if extractFiles && quickpkg {
					err = portage.QuickpkgPackageFiles(meta, rootfs, pkgdir, dir, ignoreErrors)
				} else if extractFiles {
					err = portage.PackPackageFiles(meta, rootfs, dir, ignoreErrors)
				}
				if err != nil {
					Fatal(err)
				}

				if extractMeta {
					// The COUNTER of the installed package is not valid
					// on the system where the package will be installed.
					meta.COUNTER = fmt.Sprintf("%d", counter)

					err = meta.WriteMetadata2Dir(dir, opts)
					if err != nil {
						Fatal(fmt.Sprintf("[%s] Error on generate metadata: %s",
							pkg, err.Error()))
					}
				}
			}

			Info(":panda: All done!")
		},
	}

	flags := cmd.Flags()
	flags.String("dir", "/portage", "Path where copy the files.")
	flags.String("rootfs", "/", "Path of the rootfs with the installed packages.")
	flags.BoolP("extract-meta", "m", false, "Copy the Portage metadata (/var/db/pkg).")
	flags.BoolP("extract-files", "f", true, "Copy the files of the packages.")
	flags.Bool("ignore-errors", false,
		"Ignore errors on copy files. Useful with multiple packages in the same dir.")
	flags.Bool("quickpkg", false,
		"Copy the files with the old process: create the binary package with quickpkg and extract it.")
	flags.String("pkgdir", "/var/cache/portage/packages",
		"Directory where quickpkg creates the binary package.")
	flags.Int64("counter", 0, "Value of the COUNTER written in the Portage metadata.")
	flags.Bool("from-scratch", false,
		"Generate the Portage metadata of a package not installed by Portage.")
	flags.String("files-from", "",
		"File with the list of the files of the package (one for line). Used with --from-scratch.")
	flags.String("anise-metadata", "",
		"Anise extra metadata file (*.extra-metadata.json.zstd) with the files of the package. Used with --from-scratch.")

	return cmd
}
