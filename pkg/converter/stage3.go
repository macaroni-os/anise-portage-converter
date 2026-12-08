/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package converter

import (
	"fmt"
	"path/filepath"

	"github.com/macaroni-os/anise-portage-converter/pkg/specs"
	. "github.com/macaroni-os/anise/pkg/logger"
	anise_pkg "github.com/macaroni-os/anise/pkg/package"
	anise_tree "github.com/macaroni-os/anise/pkg/v2/tree"
)

func (pc *PortageConverter) Stage3() error {

	InfoC(GetAurora().Bold("Stage3 Starting..."))

	if len(pc.Solutions) == 0 {
		InfoC(GetAurora().Bold("Stage3: No solutions to elaborate. Nothing to do."))
		return nil
	}

	err := pc.reloadTrees()
	if err != nil {
		return err
	}

	solver := pc.newBuildSolver()

	for _, pkg := range pc.Solutions {

		if pkg.Upgrade && !pc.Override {
			continue
		}

		pack := pkg.ToPack(true)
		resolvedRuntimeConflicts := []*anise_pkg.DefaultPackage{}
		resolvedBuildConflicts := []*anise_pkg.DefaultPackage{}

		// Check buildtime requires
		DebugC(GetAurora().Bold(fmt.Sprintf("[%s/%s-%s]",
			pack.GetCategory(), pack.GetName(), pack.GetVersion())),
			"Checking buildtime dependencies...")

		tree := anise_tree.NewTreeIdx(pkg.PackageDir, false)
		version := &anise_tree.TreeIdxPkg{Version: pack.Version, Path: "definition.yaml"}
		build, _, err := solver.LoadCompilationSpec(tree, version, pack)
		if err != nil {
			return err
		}
		pReciper := build.DefaultPackage
		if !pReciper.Matches(pack) {
			return fmt.Errorf("expected package %s in %s, found %s",
				pack.HumanReadableString(), pkg.PackageDir, pReciper.HumanReadableString())
		}

		// Ensure to use use flags from the tree. Could be mutated.
		pkg.Package.UseFlags = pReciper.GetUses()

		// Drop conflicts not present on tree
		buildConflicts := pReciper.GetConflicts()
		for _, dep := range buildConflicts {
			pp, _ := pc.FindBuildtimePackages(dep)
			if len(pp) == 0 {
				pp, _ = pc.FindRuntimePackages(dep)
			}

			if len(pp) == 0 {
				InfoC(fmt.Sprintf("[%s/%s-%s] Dropping buildtime conflict %s/%s not available in tree.",
					pack.GetCategory(), pack.GetName(), pack.GetVersion(),
					dep.GetCategory(), dep.GetName(),
				))
			} else {
				resolvedBuildConflicts = append(resolvedBuildConflicts, dep)
			}
		}

		buildDeps := pReciper.GetRequires()
		resolvedBuildtimeDeps := pruneRequirements(pReciper, pc.FindBuildtimePackages)
		buildtimeDepsRemoved := len(buildDeps) - len(resolvedBuildtimeDeps)
		buildtimeConflictsRemoved := len(buildConflicts) - len(resolvedBuildConflicts)
		updateBuildDeps := buildtimeDepsRemoved > 0 || buildtimeConflictsRemoved > 0

		// Check runtime requires
		defFile := filepath.Join(pkg.PackageDir, version.Path)
		pReciper, err = anise_tree.ReadDefinitionFile(defFile)
		if err != nil {
			return err
		}

		// Drop conflicts not present on tree
		conflicts := pReciper.GetConflicts()
		if len(conflicts) > 0 {

			// Check for artefact replacements
			art, _ := pc.Specs.GetArtefactByPackage(pkg.Package.GetPackageNameWithSlot())

			for _, dep := range conflicts {

				pcpkg := &specs.PortageConverterPkg{
					Name:     dep.GetName(),
					Category: dep.GetCategory(),
					Version:  dep.GetVersion(),
				}

				// Check if the conflict is defined at specs level and keep it if
				// it's present.
				if art != nil && art.HasRuntimeMutations() && art.HasConflict(pcpkg) {
					resolvedRuntimeConflicts = append(resolvedRuntimeConflicts, dep)
					continue
				}

				pp, _ := pc.FindRuntimePackages(dep)
				if len(pp) == 0 {
					InfoC(fmt.Sprintf("[%s/%s-%s] Dropping runtime conflict %s/%s not available in tree.",
						pack.GetCategory(), pack.GetName(), pack.GetVersion(),
						dep.GetCategory(), dep.GetName(),
					))
				} else {
					resolvedRuntimeConflicts = append(resolvedRuntimeConflicts, dep)
				}
			}
		}

		runtimeDeps := pReciper.GetRequires()
		resolvedRuntimeDeps := pruneRequirements(pReciper, pc.FindRuntimePackages)
		runtimeDepsRemoved := len(runtimeDeps) - len(resolvedRuntimeDeps)
		runtimeConflictsRemoved := len(conflicts) - len(resolvedRuntimeConflicts)
		updateRuntimeDeps := runtimeDepsRemoved > 0 || runtimeConflictsRemoved > 0

		// Write definition
		if updateRuntimeDeps {

			pReciper.Requires(resolvedRuntimeDeps)
			pReciper.Conflicts(resolvedRuntimeConflicts)

			err = anise_tree.WriteDefinitionFile(pReciper, defFile)
			if err != nil {
				return err
			}
		}

		// Write build.yaml
		if updateBuildDeps {

			buildFile := filepath.Join(pkg.PackageDir, "build.yaml")
			// Load the build definition for this version.
			buildPack, err := NewAniseCompilationSpecSanitizedFromFile(buildFile)
			if err != nil {
				return err
			}

			buildPack.Requires(resolvedBuildtimeDeps)
			buildPack.Conflicts(resolvedBuildConflicts)

			err = buildPack.WriteBuildDefinition(buildFile)
			if err != nil {
				return err
			}

		}

		if updateBuildDeps || updateRuntimeDeps {
			InfoC(GetAurora().Bold(
				fmt.Sprintf(
					":angel: [%s/%s-%s] removed: r.deps %d, r.conflicts %d, b.deps %d, b.conflicts %d.",
					pack.GetCategory(), pack.GetName(), pack.GetVersion(),
					runtimeDepsRemoved, runtimeConflictsRemoved,
					buildtimeDepsRemoved, buildtimeConflictsRemoved,
				)))
		}

	}

	return nil
}
