/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package reposcan

import (
	_gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Helpers to build the expected dependencies tree.

func atomDep(atom string) *GentooDependency {
	ans, err := NewGentooDependency(atom, "")
	Expect(err).ShouldNot(HaveOccurred())
	return ans
}

func useDep(use string, subdeps ...*GentooDependency) *GentooDependency {
	ans, err := NewGentooDependencyWithSubdeps("", use,
		append([]*GentooDependency{}, subdeps...))
	Expect(err).ShouldNot(HaveOccurred())
	return ans
}

func groupDep(subdeps ...*GentooDependency) *GentooDependency {
	return useDep("", subdeps...)
}

func orDep(subdeps ...*GentooDependency) *GentooDependency {
	ans := groupDep(subdeps...)
	ans.DepInOr = true
	return ans
}

var _ = Describe("Gentoo dependencies parser", func() {

	DescribeTable("parses the dependencies tree",
		func(deps string, expected func() []*GentooDependency) {
			gr, err := ParseDependencies(deps)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(gr.Dependencies).Should(Equal(expected()))
		},

		Entry("empty string", "",
			func() []*GentooDependency { return []*GentooDependency{} }),

		Entry("multiple atoms", "a-b/c >=d-e/f-1.2:2= !g-h/i",
			func() []*GentooDependency {
				return []*GentooDependency{
					atomDep("a-b/c"), atomDep(">=d-e/f-1.2:2"), atomDep("!g-h/i"),
				}
			}),

		Entry("atoms on multiple lines with tabs", "\n\ta-b/c\n\t\td-e/f  \n",
			func() []*GentooDependency {
				return []*GentooDependency{atomDep("a-b/c"), atomDep("d-e/f")}
			}),

		Entry("USE dependencies are dropped", "a-b/c:2[foo,-bar(+)?,baz=] d-e/f[python_targets_python3_8(-)]",
			func() []*GentooDependency {
				return []*GentooDependency{atomDep("a-b/c:2"), atomDep("d-e/f")}
			}),

		Entry("use flag", "foo? ( a-b/c d-e/f )",
			func() []*GentooDependency {
				return []*GentooDependency{useDep("foo", atomDep("a-b/c"), atomDep("d-e/f"))}
			}),

		Entry("negated use flag", "!foo? ( a-b/c )",
			func() []*GentooDependency {
				return []*GentooDependency{useDep("!foo", atomDep("a-b/c"))}
			}),

		Entry("empty use flag", "foo? ( ) a-b/c",
			func() []*GentooDependency {
				return []*GentooDependency{useDep("foo"), atomDep("a-b/c")}
			}),

		Entry("nested use flags", "foo? ( bar? ( !baz? ( a-b/c ) ) d-e/f ) g-h/i",
			func() []*GentooDependency {
				return []*GentooDependency{
					useDep("foo",
						useDep("bar", useDep("!baz", atomDep("a-b/c"))),
						atomDep("d-e/f"),
					),
					atomDep("g-h/i"),
				}
			}),

		Entry("or", "|| ( a-b/c d-e/f ) g-h/i",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(atomDep("a-b/c"), atomDep("d-e/f")),
					atomDep("g-h/i"),
				}
			}),

		Entry("or inside a use flag", "foo? ( || ( a-b/c d-e/f ) g-h/i ) j-k/l",
			func() []*GentooDependency {
				return []*GentooDependency{
					useDep("foo",
						orDep(atomDep("a-b/c"), atomDep("d-e/f")),
						atomDep("g-h/i"),
					),
					atomDep("j-k/l"),
				}
			}),

		Entry("or as the only element of a use flag", "foo? ( || ( a-b/c d-e/f ) )",
			func() []*GentooDependency {
				return []*GentooDependency{
					useDep("foo", orDep(atomDep("a-b/c"), atomDep("d-e/f"))),
				}
			}),

		Entry("group inside an or followed by multiple alternatives",
			"|| ( ( a-b/c d-e/f ) g-h/i j-k/l ) m-n/o",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(
						groupDep(atomDep("a-b/c"), atomDep("d-e/f")),
						atomDep("g-h/i"), atomDep("j-k/l"),
					),
					atomDep("m-n/o"),
				}
			}),

		Entry("multiple groups inside an or",
			"|| ( ( a-b/c d-e/f ) ( g-h/i j-k/l ) )",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(
						groupDep(atomDep("a-b/c"), atomDep("d-e/f")),
						groupDep(atomDep("g-h/i"), atomDep("j-k/l")),
					),
				}
			}),

		Entry("use flag inside an or followed by multiple alternatives",
			"|| ( foo? ( a-b/c ) d-e/f g-h/i )",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(useDep("foo", atomDep("a-b/c")), atomDep("d-e/f"), atomDep("g-h/i")),
				}
			}),

		Entry("or inside an or", "|| ( || ( a-b/c d-e/f ) g-h/i )",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(orDep(atomDep("a-b/c"), atomDep("d-e/f")), atomDep("g-h/i")),
				}
			}),

		Entry("or inside a group inside an or", "|| ( ( a-b/c || ( d-e/f g-h/i ) ) j-k/l )",
			func() []*GentooDependency {
				return []*GentooDependency{
					orDep(
						groupDep(atomDep("a-b/c"), orDep(atomDep("d-e/f"), atomDep("g-h/i"))),
						atomDep("j-k/l"),
					),
				}
			}),

		Entry("group outside an or is flattened", "( a-b/c d-e/f ) g-h/i",
			func() []*GentooDependency {
				return []*GentooDependency{atomDep("a-b/c"), atomDep("d-e/f"), atomDep("g-h/i")}
			}),

		Entry("group inside a use flag is flattened", "foo? ( ( a-b/c d-e/f ) )",
			func() []*GentooDependency {
				return []*GentooDependency{useDep("foo", atomDep("a-b/c"), atomDep("d-e/f"))}
			}),

		Entry("or on multiple lines", "a-b/c\n\t|| (\n\t\td-e/f\n\t\tg-h/i\n\t)\n",
			func() []*GentooDependency {
				return []*GentooDependency{
					atomDep("a-b/c"),
					orDep(atomDep("d-e/f"), atomDep("g-h/i")),
				}
			}),
	)

	DescribeTable("returns an error with invalid syntax",
		func(deps string) {
			_, err := ParseDependencies(deps)
			Expect(err).Should(HaveOccurred())
		},
		Entry("missing close parenthesis", "foo? ( a-b/c"),
		Entry("missing close parenthesis of or", "|| ( a-b/c d-e/f"),
		Entry("unexpected close parenthesis", "a-b/c )"),
		Entry("or without parenthesis", "|| a-b/c"),
		Entry("use flag without parenthesis", "foo? a-b/c"),
		Entry("use flag at the end", "a-b/c foo?"),
	)

	Context("atoms", func() {

		It("handles the strong blocker as a blocker", func() {
			d := atomDep("!!a-b/c")
			Expect(d.Dep.Category).Should(Equal("a-b"))
			Expect(d.Dep.Name).Should(Equal("c"))
			Expect(d.Dep.Condition).Should(Equal(_gentoo.PackageCond(_gentoo.PkgCondNot)))
		})

		DescribeTable("drops the slot operators and the sub-slot",
			func(atom, slot string) {
				Expect(atomDep(atom).Dep.Slot).Should(Equal(slot))
			},
			Entry("without slot", "a-b/c", "0"),
			Entry("any slot :=", "a-b/c:=", "0"),
			Entry("any slot :*", "a-b/c:*", "0"),
			Entry("slot with =", "a-b/c:2=", "2"),
			Entry("slot with sub-slot", "a-b/c:2/2.1", "2"),
			Entry("slot with sub-slot and =", ">=a-b/c-1.2:2/2.1=", "2"),
		)

		It("parses the version", func() {
			d := atomDep(">=a-b/c-1.2_rc1-r2:2=")
			Expect(d.Dep.Version).Should(Equal("1.2"))
			Expect(d.Dep.VersionSuffix).Should(Equal("_rc1-r2"))
			Expect(d.Dep.Condition).Should(Equal(_gentoo.PackageCond(_gentoo.PkgCondGreaterEqual)))
		})
	})

	It("retrieves the use flags of nested dependencies", func() {
		gr, err := ParseDependencies("foo? ( bar? ( !baz? ( a-b/c ) ) ) || ( qux? ( d-e/f ) g-h/i )")
		Expect(err).ShouldNot(HaveOccurred())
		Expect(gr.GetUseFlags()).Should(ConsistOf("foo", "bar", "baz", "qux"))
	})

	It("retrieves all the atoms of nested dependencies", func() {
		gr, err := ParseDependencies("foo? ( || ( a-b/c ( d-e/f g-h/i ) ) ) j-k/l")
		Expect(err).ShouldNot(HaveOccurred())

		names := []string{}
		for _, d := range gr.GetDependencies() {
			names = append(names, d.Dep.GetPackageName())
		}
		Expect(names).Should(ConsistOf("a-b/c", "d-e/f", "g-h/i", "j-k/l"))
	})
})
