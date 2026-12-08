/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package converter

import (
	"slices"
	"strings"

	anise_pkg "github.com/macaroni-os/anise/pkg/package"
)

func admitsVersion(dep, pkg *anise_pkg.DefaultPackage) bool {
	if !dep.AtomMatches(pkg) {
		return false
	}
	if dep.Version == "" || dep.Version == ">=0" {
		return true
	}

	selector, err := dep.ToGentooPackage()
	if err != nil {
		return false
	}
	version, err := pkg.ToGentooPackage()
	if err != nil {
		return false
	}
	admitted, _ := selector.Admit(version)
	return admitted
}

// Prune a requirement only when every version of another requirement brings it in.
func pruneRequirements(pkg *anise_pkg.DefaultPackage,
	find func(*anise_pkg.DefaultPackage) (anise_pkg.DefaultPackages, error)) []*anise_pkg.DefaultPackage {

	deps := slices.Clone(pkg.GetRequires())
	cache := make(map[string]anise_pkg.DefaultPackages)

	for i := 0; i < len(deps); {
		redundant := false

		for j, via := range deps {
			if i == j || deps[i].AtomMatches(via) || via.PackageName() == pkg.PackageName() {
				continue
			}

			if requiresThrough(deps[i], via, find, cache) {
				redundant = true
				break
			}
		}

		if redundant {
			deps = slices.Delete(deps, i, i+1)
		} else {
			i++
		}
	}

	return deps
}

// Check if the requirement req of a package covers the requirement dep.
func coversRequirement(req, dep *anise_pkg.DefaultPackage) bool {
	if !req.AtomMatches(dep) || !slices.Equal(req.UseFlags, dep.UseFlags) {
		return false
	}

	if dep.Version == req.Version || dep.Version == "" || dep.Version == ">=0" {
		return true
	}

	// Only a fixed version (with or without =) could be admitted by dep.
	if req.Version == "" || strings.ContainsAny(strings.TrimPrefix(req.Version, "="), "<>=!") {
		return false
	}

	return admitsVersion(dep, req)
}

func requiresThrough(dep, via *anise_pkg.DefaultPackage,
	find func(*anise_pkg.DefaultPackage) (anise_pkg.DefaultPackages, error),
	cache map[string]anise_pkg.DefaultPackages) bool {

	key := via.GetFingerPrint()
	candidates, ok := cache[key]
	if !ok {
		candidates, _ = find(via)
		cache[key] = candidates
	}

	if len(candidates) == 0 {
		return false
	}

	for _, candidate := range candidates {
		implied := false

		for _, req := range candidate.GetRequires() {
			if coversRequirement(req, dep) {
				implied = true
				break
			}
		}

		if !implied {
			return false
		}
	}

	return true
}
