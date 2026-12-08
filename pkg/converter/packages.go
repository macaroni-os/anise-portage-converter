/*
	Copyright © 2021-2026 Macaroni OS Linux
	See AUTHORS and LICENSE for the license details and contributors.
*/

package converter

import (
	"fmt"
	"path/filepath"

	"github.com/macaroni-os/anise/anise-build/pkg/v2/solver"
	anise_pkg "github.com/macaroni-os/anise/pkg/package"
	"github.com/macaroni-os/anise/pkg/v2/compiler/types/artifact"
	anise_tree "github.com/macaroni-os/anise/pkg/v2/tree"
)

func (pc *PortageConverter) packageIndexes(pTarget *anise_pkg.DefaultPackage) ([]*anise_tree.TreeIdx, error) {
	// Without version the ForestGuard doesn't match any package.
	selector := *pTarget
	if selector.Version == "" {
		selector.Version = ">=0"
	}

	treesIdx, err := pc.ForestGuard.SearchPackage(&selector)
	if err != nil {
		return nil, err
	}

	if len(treesIdx) == 0 {
		treesIdx, err = pc.ForestGuard.SearchProvides(&selector)
		if err != nil {
			return nil, err
		}
	}

	if len(treesIdx) == 0 {
		return nil, fmt.Errorf("no packages found for package %s", pTarget.HumanReadableString())
	}

	return treesIdx, nil
}

func (pc *PortageConverter) FindRuntimePackages(pTarget *anise_pkg.DefaultPackage) (anise_pkg.DefaultPackages, error) {
	ans := anise_pkg.DefaultPackages{}

	treesIdx, err := pc.packageIndexes(pTarget)
	if err != nil {
		return nil, err
	}

	for _, tree := range treesIdx {
		// Load all availables packages
		versions, _ := tree.GetPackageVersions(pTarget.PackageName())

		for _, version := range versions {

			defFile := filepath.Join(tree.TreePath, tree.BaseDir, version.Path)

			// Read the definition.yaml or the package from the collection.yaml
			var p *anise_pkg.DefaultPackage
			if version.IsCollection() {
				atom := anise_pkg.NewPackageWithCatThin(pTarget.Category, pTarget.Name, version.Version)
				p, err = anise_tree.ReadDefinitionFromCollection(defFile, atom)
			} else {
				p, err = anise_tree.ReadDefinitionFile(defFile)
			}
			if err != nil {
				return nil, err
			}

			p.SetPath(filepath.Dir(defFile))
			ans = append(ans, p)
		}
	}

	return ans, nil
}

func (pc *PortageConverter) newBuildSolver() *solver.BuildSolver {
	buildOpts := solver.NewBuildSolverOpts()
	s := solver.NewBuildSolver(pc.Config, buildOpts)

	// Setup the forest guard for the solver
	s.SetForestGuard(pc.ForestGuard)
	s.SetRenderEngine(pc.RenderEngine)
	return s
}

func (pc *PortageConverter) FindBuildtimePackages(pTarget *anise_pkg.DefaultPackage) (anise_pkg.DefaultPackages, error) {
	ans := anise_pkg.DefaultPackages{}

	treesIdx, err := pc.packageIndexes(pTarget)
	if err != nil {
		return nil, err
	}

	s := pc.newBuildSolver()

	for _, tree := range treesIdx {
		// Load all availables packages
		versions, _ := tree.GetPackageVersions(pTarget.PackageName())

		for _, version := range versions {
			cs, pkgPath, err := s.LoadCompilationSpec(tree, version, pTarget)
			if err != nil {
				return nil, fmt.Errorf("error on load compilation specs for %s-%s: %s",
					pTarget.PackageName(), version.Version, err.Error())
			}

			art := artifact.NewPackageArtifact(pkgPath)
			art.CompileSpec = cs.ToSpec()
			p := art.GetPackage()
			p.SetPath(pkgPath)
			ans = append(ans, p)
		}
	}

	return ans, nil
}

func (pc *PortageConverter) FindBuildtimePackage(pTarget *anise_pkg.DefaultPackage) (*anise_pkg.DefaultPackage, error) {
	pkgs, err := pc.FindBuildtimePackages(pTarget)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found for package %s", pTarget.HumanReadableString())
	}
	return pkgs[0], nil
}

func (pc *PortageConverter) FindRuntimePackage(pTarget *anise_pkg.DefaultPackage) (*anise_pkg.DefaultPackage, error) {
	pkgs, err := pc.FindRuntimePackages(pTarget)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found for package %s", pTarget.HumanReadableString())
	}
	return pkgs[0], nil
}
