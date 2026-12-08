/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package reposcan

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	. "github.com/macaroni-os/anise/pkg/logger"
	_gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
)

type GentooDependency struct {
	Use          string
	UseCondition _gentoo.PackageCond
	SubDeps      []*GentooDependency
	Dep          *_gentoo.GentooPackage
	DepInOr      bool
}

type EbuildDependencies struct {
	Dependencies []*GentooDependency
}

func NewGentooDependency(pkg, use string) (*GentooDependency, error) {
	var err error
	ans := &GentooDependency{
		Use:     use,
		SubDeps: make([]*GentooDependency, 0),
	}

	if strings.HasPrefix(use, "!") {
		ans.Use = ans.Use[1:]
		ans.UseCondition = _gentoo.PkgCondNot
	}

	if pkg != "" {
		// The strong blocker (!!) is handled as a blocker.
		if strings.HasPrefix(pkg, "!!") {
			pkg = pkg[1:]
		}

		ans.Dep, err = _gentoo.ParsePackageStr(pkg)
		if err != nil {
			return nil, err
		}

		// Drop the slot operators (:= and :*) and the sub-slot.
		slot := strings.TrimRight(ans.Dep.Slot, "=*")
		slot = strings.Split(slot, "/")[0]
		if slot == "" {
			slot = "0"
		}
		ans.Dep.Slot = slot

		// TODO: Fix this on parsing phase for handle correctly ${PV}
		if strings.HasSuffix(ans.Dep.Name, "-") {
			ans.Dep.Name = ans.Dep.Name[:len(ans.Dep.Name)-1]
		}

	}

	return ans, nil
}

func NewGentooDependencyWithSubdeps(pkg, use string, subdeps []*GentooDependency) (*GentooDependency, error) {
	ans, err := NewGentooDependency(pkg, use)
	if err != nil {
		return ans, err
	}

	ans.SubDeps = subdeps
	return ans, nil
}

func (d *GentooDependency) String() string {
	if d.Dep != nil {
		return fmt.Sprintf("%s (%v)", d.Dep, d.DepInOr)
	} else {
		return fmt.Sprintf("%s %d %s (%v)", d.Use, d.UseCondition, d.SubDeps, d.DepInOr)
	}
}

func (d *GentooDependency) GetDepsList() []*GentooDependency {
	ans := make([]*GentooDependency, 0)

	if len(d.SubDeps) > 0 {
		for _, d2 := range d.SubDeps {
			list := d2.GetDepsList()
			ans = append(ans, list...)
		}
	}

	if d.Dep != nil {
		ans = append(ans, d)
	}

	return ans
}

func (d *GentooDependency) GetUseFlags() []string {
	ans := []string{}

	if d.Use != "" {
		ans = append(ans, d.Use)
	}

	if len(d.SubDeps) > 0 {
		for _, sd := range d.SubDeps {
			ul := sd.GetUseFlags()
			if len(ul) > 0 {
				ans = append(ans, ul...)
			}
		}
	}

	return ans
}

func (d *GentooDependency) AddSubDependency(pkg, use string) (*GentooDependency, error) {
	ans, err := NewGentooDependency(pkg, use)
	if err != nil {
		return nil, err
	}

	d.SubDeps = append(d.SubDeps, ans)

	return ans, nil
}

func (r *EbuildDependencies) GetDependencies() []*GentooDependency {
	ans := make([]*GentooDependency, 0)

	for _, d := range r.Dependencies {
		list := d.GetDepsList()
		ans = append(ans, list...)
	}

	// the same dependency could be available in multiple use flags.
	// It's needed avoid duplicate. The order is maintained.
	m := make(map[string]bool, 0)
	deps := make([]*GentooDependency, 0)
	for _, p := range ans {
		if _, present := m[p.String()]; !present {
			m[p.String()] = true
			deps = append(deps, p)
		}
	}

	return deps
}

func (r *EbuildDependencies) GetUseFlags() []string {
	ans := []string{}

	for _, d := range r.Dependencies {
		ul := d.GetUseFlags()
		if len(ul) > 0 {
			ans = append(ans, ul...)
		}
	}

	// Drop duplicate. The order is maintained.
	m := make(map[string]bool, 0)
	flags := []string{}
	for _, u := range ans {
		if _, present := m[u]; !present {
			m[u] = true
			flags = append(flags, u)
		}
	}

	return flags
}

// Parse the dependencies with one or more dependencies for line.
// Kept for compatibility: ParseDependencies supports multiple lines.
func ParseDependenciesMultiline(rdepend string) (*EbuildDependencies, error) {
	return ParseDependencies(rdepend)
}

// Parse the dependencies string (DEPEND, RDEPEND, BDEPEND, etc.) with the
// syntax defined by the PMS:
//   - atom (with blockers ! and !!, slot and USE dependencies [...])
//   - use? ( ... ) and !use? ( ... )
//   - || ( ... ) where every element is an alternative
//   - ( ... ) all-of group. Inside an || it's an alternative, outside it's
//     equal to its dependencies.
func ParseDependencies(rdepend string) (*EbuildDependencies, error) {
	ans := &EbuildDependencies{
		Dependencies: make([]*GentooDependency, 0),
	}

	// The root node contains the dependencies of the first level.
	root, _ := NewGentooDependency("", "")
	stack := []*GentooDependency{root}
	// The || or use? node that waits the open parenthesis.
	var pending *GentooDependency
	var err error

	// The USE dependencies [...] are dropped.
	reg := regexp.MustCompile(`\[.*\]`)

	for _, token := range strings.Fields(rdepend) {
		token = reg.ReplaceAllString(token, "")
		if token == "" {
			continue
		}

		if pending != nil && token != "(" {
			return nil, fmt.Errorf("expected ( after %s?, found %s", pending.Use, token)
		}

		parent := stack[len(stack)-1]

		switch {
		case token == "(":
			node := pending
			if node == nil {
				// POST: all-of group
				node, _ = NewGentooDependency("", "")
			}
			pending = nil
			stack = append(stack, node)

		case token == ")":
			if len(stack) == 1 {
				return nil, errors.New("Unexpected round parenthesis on empty stack")
			}

			stack = stack[:len(stack)-1]
			node := parent
			parent = stack[len(stack)-1]

			if node.Use == "" && !node.DepInOr && !parent.DepInOr {
				// Outside of an OR the group is equal to its dependencies.
				parent.SubDeps = append(parent.SubDeps, node.SubDeps...)
			} else {
				parent.SubDeps = append(parent.SubDeps, node)
			}

		case token == "||":
			pending, _ = NewGentooDependency("", "")
			pending.DepInOr = true

		case len(token) > 1 && strings.HasSuffix(token, "?"):
			pending, err = NewGentooDependency("", strings.TrimSuffix(token, "?"))
			if err != nil {
				return nil, err
			}

		default:
			dep, err := NewGentooDependency(token, "")
			if err != nil {
				if len(stack) == 1 {
					Debug("Ignoring dep", token)
					continue
				}
				return nil, errors.New("Invalid dep " + token + ": " + err.Error())
			}

			parent.SubDeps = append(parent.SubDeps, dep)
		}
	}

	if pending != nil || len(stack) > 1 {
		return nil, errors.New("Missing round parenthesis close")
	}

	ans.Dependencies = root.SubDeps

	return ans, nil
}
