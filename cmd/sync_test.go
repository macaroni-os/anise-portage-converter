/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package cmd

import (
	"github.com/geaaru/pkgs-checker/pkg/gentoo"
	"github.com/macaroni-os/anise-portage-converter/pkg/reposcan"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Sync RDEPEND", func() {

	// Create the task with the installed packages.
	newTask := func(pkgs ...string) *PortageSyncTask {
		task := &PortageSyncTask{
			Packages: make(map[string][]*gentoo.PortageMetaData, 0),
		}
		for _, p := range pkgs {
			gp, err := gentoo.ParsePackageStr(p)
			Expect(err).ShouldNot(HaveOccurred())
			key := gp.GetPackageName()
			task.Packages[key] = append(task.Packages[key], gentoo.NewPortageMetaData(gp))
		}
		return task
	}

	atoms := func(rdepend string, use []string, task *PortageSyncTask) []string {
		deps, err := reposcan.ParseDependencies(rdepend)
		Expect(err).ShouldNot(HaveOccurred())

		ans := []string{}
		for _, d := range getRdependAtoms(deps.Dependencies, use, task) {
			ans = append(ans, d.Dep.GetPackageNameWithSlot())
		}
		return ans
	}

	DescribeTable("retrieves the atoms",
		func(rdepend string, use, installed, expected []string) {
			Expect(atoms(rdepend, use, newTask(installed...))).Should(Equal(expected))
		},

		Entry("simple atoms", "a-b/c !d-e/f", nil,
			[]string{"a-b/c-1"},
			[]string{"a-b/c", "d-e/f"}),

		Entry("enabled and disabled use flags", "foo? ( a-b/c ) bar? ( d-e/f ) !bar? ( g-h/i )",
			[]string{"foo"},
			[]string{},
			[]string{"a-b/c", "g-h/i"}),

		Entry("or with the first alternative installed", "|| ( a-b/c d-e/f )", nil,
			[]string{"a-b/c-1", "d-e/f-1"},
			[]string{"a-b/c"}),

		Entry("or with the second alternative installed", "|| ( a-b/c d-e/f )", nil,
			[]string{"d-e/f-1"},
			[]string{"d-e/f"}),

		Entry("or without alternatives installed", "|| ( a-b/c d-e/f ) g-h/i", nil,
			[]string{},
			[]string{"g-h/i"}),

		Entry("or with version not satisfied", "|| ( >=a-b/c-2 d-e/f )", nil,
			[]string{"a-b/c-1", "d-e/f-1"},
			[]string{"d-e/f"}),

		Entry("or with slot", "|| ( dev-lang/python:3.13 dev-lang/python:3.12 )", nil,
			[]string{"dev-lang/python-3.12.1:3.12/3.12"},
			[]string{"dev-lang/python:3.12"}),

		Entry("or with group partially installed", "|| ( ( a-b/c d-e/f ) g-h/i )", nil,
			[]string{"a-b/c-1", "g-h/i-1"},
			[]string{"g-h/i"}),

		Entry("or with group installed", "|| ( ( a-b/c d-e/f ) g-h/i )", nil,
			[]string{"a-b/c-1", "d-e/f-1", "g-h/i-1"},
			[]string{"a-b/c", "d-e/f"}),

		Entry("or with use flag disabled", "|| ( foo? ( a-b/c ) d-e/f )", nil,
			[]string{"a-b/c-1", "d-e/f-1"},
			// The alternatives with use flag disabled are ignored.
			[]string{"d-e/f"}),

		Entry("or with all the alternatives disabled", "|| ( foo? ( a-b/c ) bar? ( d-e/f ) ) g-h/i", nil,
			[]string{"a-b/c-1", "d-e/f-1"},
			[]string{"g-h/i"}),

		Entry("or with use flag enabled", "|| ( foo? ( a-b/c ) d-e/f )",
			[]string{"foo"},
			[]string{"a-b/c-1", "d-e/f-1"},
			[]string{"a-b/c"}),

		Entry("or inside use flag", "foo? ( || ( a-b/c d-e/f ) )",
			[]string{"foo"},
			[]string{"d-e/f-1"},
			[]string{"d-e/f"}),
	)
})
