/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package reposcan

import (
	"strings"

	"github.com/macaroni-os/anise-portage-converter/pkg/specs"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("RepoScanResolver", func() {

	var resolver *RepoScanResolver
	var opts *specs.PortageResolverOpts

	// Add an atom to the resolver map. The slot is defined with the
	// atom (ex. dev-lang/python-3.12.1:3.12).
	addAtom := func(atom, keywords string, metadata map[string]string) {
		slot := "0"
		if strings.Contains(atom, ":") {
			slot = atom[strings.Index(atom, ":")+1:]
			atom = atom[:strings.Index(atom, ":")]
		}

		catpkg := atom[:strings.LastIndex(atom, "-")]
		if strings.Contains(atom, "-r") {
			catpkg = catpkg[:strings.LastIndex(catpkg, "-")]
		}

		m := map[string]string{
			"SLOT":     slot,
			"KEYWORDS": keywords,
		}
		for k, v := range metadata {
			m[k] = v
		}

		resolver.Map[catpkg] = append(resolver.Map[catpkg], RepoScanAtom{
			Atom:     atom,
			Category: catpkg[:strings.Index(catpkg, "/")],
			Package:  catpkg[strings.Index(catpkg, "/")+1:],
			CatPkg:   catpkg,
			Metadata: m,
		})
	}

	// Resolve the package target with the RDEPEND defined in input.
	resolve := func(rdepend string) (*specs.PortageSolution, error) {
		addAtom("app-misc/target-1.0", "amd64", map[string]string{
			"RDEPEND": rdepend,
		})
		return resolver.Resolve("app-misc/target", opts)
	}

	names := func(solution *specs.PortageSolution) []string {
		ans := []string{}
		for _, d := range solution.RuntimeDeps {
			ans = append(ans, d.GetPackageNameWithSlot())
		}
		return ans
	}

	BeforeEach(func() {
		resolver = NewRepoScanResolver()
		opts = specs.NewPortageResolverOpts()

		addAtom("a-b/c-1.0", "amd64", nil)
		addAtom("d-e/f-1.0", "amd64", nil)
		addAtom("g-h/i-1.0", "amd64", nil)
		addAtom("dev-lang/python-3.12.1:3.12", "amd64", nil)
	})

	Context("or dependencies", func() {

		It("uses the first alternative available", func() {
			solution, err := resolve("|| ( x-y/missing a-b/c d-e/f )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
		})

		It("uses the alternative with the slot available", func() {
			solution, err := resolve("|| ( dev-lang/python:3.13 dev-lang/python:3.12 )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"dev-lang/python:3.12"}))
		})

		It("uses a group if all the dependencies are available", func() {
			solution, err := resolve("|| ( ( a-b/c d-e/f ) g-h/i )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c", "d-e/f"}))
		})

		It("skips a group with dependencies not available", func() {
			solution, err := resolve("|| ( ( a-b/c x-y/missing ) g-h/i )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"g-h/i"}))
		})

		It("uses an alternative with use flag enabled", func() {
			opts.EnableUseFlags = []string{"foo"}
			solution, err := resolve("|| ( foo? ( a-b/c ) d-e/f )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
		})

		It("skips an alternative with use flag disabled", func() {
			opts.DisabledUseFlags = []string{"foo"}
			solution, err := resolve("|| ( foo? ( a-b/c ) d-e/f )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"d-e/f"}))
		})

		It("resolves the atoms with enabled use flags", func() {
			opts.EnableUseFlags = []string{"foo"}
			solution, err := resolve("|| ( a-b/c d-e/f )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
		})

		It("resolves an or inside an or", func() {
			solution, err := resolve("|| ( || ( x-y/missing d-e/f ) a-b/c )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"d-e/f"}))
		})

		It("resolves an or inside a use flag", func() {
			opts.EnableUseFlags = []string{"foo"}
			solution, err := resolve("foo? ( || ( x-y/missing g-h/i ) )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"g-h/i"}))
		})

		It("ignores an or with all the alternatives disabled", func() {
			opts.DisabledUseFlags = []string{"foo", "bar"}
			solution, err := resolve("|| ( foo? ( a-b/c ) bar? ( d-e/f ) ) g-h/i")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"g-h/i"}))
		})

		It("returns an error without alternatives available", func() {
			_, err := resolve("|| ( x-y/missing x-y/missing2 )")
			Expect(err).Should(HaveOccurred())
		})

		It("ignores an or without alternatives available with ignore missing deps", func() {
			resolver.SetIgnoreMissingDeps(true)
			solution, err := resolve("|| ( x-y/missing x-y/missing2 ) a-b/c")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
		})
	})

	Context("use flags", func() {

		It("uses the negated use flag of a flag disabled by the rules", func() {
			resolver.SetDisabledUseFlags([]string{"test"})
			solution, err := resolve("!test? ( a-b/c ) test? ( d-e/f )")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
			Expect(solution.Package.UseFlags).Should(Equal([]string{"-test"}))
		})

		It("assigns the use flags without duplicates", func() {
			opts.EnableUseFlags = []string{"foo"}
			addAtom("app-misc/target-1.0", "amd64", map[string]string{
				"RDEPEND": "foo? ( a-b/c ) bar? ( d-e/f )",
				"DEPEND":  "foo? ( a-b/c ) bar? ( d-e/f )",
				"BDEPEND": "bar? ( g-h/i ) foo? ( g-h/i )",
			})
			solution, err := resolver.Resolve("app-misc/target", opts)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(solution.Package.UseFlags).Should(Equal([]string{"foo", "-bar"}))
		})
	})

	Context("missing dependencies and conflicts", func() {

		It("returns an error with a missing dependency", func() {
			_, err := resolve("a-b/c x-y/missing")
			Expect(err).Should(HaveOccurred())
		})

		It("ignores a missing dependency with ignore missing deps", func() {
			resolver.SetIgnoreMissingDeps(true)
			solution, err := resolve("a-b/c x-y/missing")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"a-b/c"}))
		})

		It("adds the blockers available as conflicts", func() {
			solution, err := resolve("!a-b/c !!d-e/f !x-y/missing g-h/i")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(names(solution)).Should(Equal([]string{"g-h/i"}))

			conflicts := []string{}
			for _, c := range solution.RuntimeConflicts {
				conflicts = append(conflicts, c.GetPackageName())
			}
			Expect(conflicts).Should(Equal([]string{"a-b/c", "d-e/f"}))
		})
	})

	Context("keywords", func() {

		BeforeEach(func() {
			resolver.SetDisabledKeywords([]string{"~amd64", "-*"})
			resolver.SetContinueWithError(false)
		})

		It("admits a package with one keyword admitted", func() {
			addAtom("x-y/z-1.0", "~amd64 x86", nil)
			addAtom("x-y/w-1.0", "x86 ~amd64", nil)

			_, err := resolver.GetLastPackage("x-y/z", opts)
			Expect(err).ShouldNot(HaveOccurred())
			_, err = resolver.GetLastPackage("x-y/w", opts)
			Expect(err).ShouldNot(HaveOccurred())
		})

		It("doesn't admit a package with all the keywords disabled", func() {
			addAtom("x-y/z-1.0", "-* ~amd64", nil)

			_, err := resolver.GetLastPackage("x-y/z", opts)
			Expect(err).Should(HaveOccurred())
		})

		It("uses the last version admitted", func() {
			addAtom("x-y/z-1.0", "amd64", nil)
			addAtom("x-y/z-2.0", "~amd64", nil)

			atom, err := resolver.GetLastPackage("x-y/z", opts)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(atom.Atom).Should(Equal("x-y/z-1.0"))
		})
	})
})
