/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package converter_test

import (
	"os"
	"path/filepath"
	"strings"

	gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
	. "github.com/macaroni-os/anise-portage-converter/pkg/converter"
	"github.com/macaroni-os/anise-portage-converter/pkg/specs"
	anise_pkg "github.com/macaroni-os/anise/pkg/package"
	"github.com/macaroni-os/anise/pkg/v2/render"
	"github.com/macaroni-os/anise/pkg/v2/tree"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The fixtures are a reduced version of the specs available on
// macaroni-funtoo repository (branch terragon).
var _ = Describe("Stage4 with terragon seeds", func() {
	const (
		bzip2 = "atoms/base/app-arch/bzip2"
		which = "atoms/base/sys-apps/which"
	)

	var target string

	// Replace the build requires of the package. An empty image is ignored.
	setBuild := func(dir, image string, requires ...string) {
		file := filepath.Join(target, dir, "build.yaml")
		build, err := NewAniseCompilationSpecSanitizedFromFile(file)
		Expect(err).NotTo(HaveOccurred())

		reqs := []*anise_pkg.DefaultPackage{}
		for _, r := range requires {
			category, name, _ := strings.Cut(r, "/")
			reqs = append(reqs, &anise_pkg.DefaultPackage{
				Category: category, Name: name, Version: ">=0",
			})
		}
		build.Requires(reqs)
		Expect(build.WriteBuildDefinition(file)).To(Succeed())

		if image != "" {
			data, err := os.ReadFile(file)
			Expect(err).NotTo(HaveOccurred())
			data = append([]byte("image: "+image+"\n"), data...)
			Expect(os.WriteFile(file, data, 0644)).To(Succeed())
		}
	}

	readRequires := func(dir string) []string {
		pkg, err := tree.ReadDefinitionFile(filepath.Join(target, dir, "build.yaml"))
		Expect(err).NotTo(HaveOccurred())
		reqs := []string{}
		for _, dep := range pkg.GetRequires() {
			reqs = append(reqs, dep.PackageName())
		}
		return reqs
	}

	// Read all build.yaml files under the directory.
	snapshot := func(dir string) map[string]string {
		files, err := filepath.Glob(filepath.Join(target, dir, "*", "build.yaml"))
		Expect(err).NotTo(HaveOccurred())
		Expect(files).NotTo(BeEmpty())
		ans := map[string]string{}
		for _, f := range files {
			data, err := os.ReadFile(f)
			Expect(err).NotTo(HaveOccurred())
			ans[f] = string(data)
		}
		return ans
	}

	// Run Stage4 two times: the seeds must be untouched and the second
	// execution must not change the packages.
	runStage4 := func() {
		pc := NewPortageConverter(target, "")
		pc.Specs = &specs.PortageConverterSpecs{}
		pc.TreePaths = []string{target}
		pc.RenderEngine = render.NewRenderEngine(pc.Config)
		for _, dir := range []string{bzip2, which} {
			path := filepath.Join(target, dir)
			def, err := tree.ReadDefinitionFile(filepath.Join(path, "definition.yaml"))
			Expect(err).NotTo(HaveOccurred())
			pc.Solutions = append(pc.Solutions, &specs.PortageSolution{
				Package: gentoo.GentooPackage{
					Name: def.Name, Category: def.Category, Slot: "0", Version: def.Version,
				},
				PackageDir: path,
				Labels:     map[string]string{},
			})
		}

		seeds := snapshot("seeds")
		Expect(pc.Stage4()).To(Succeed())
		Expect(snapshot("seeds")).To(Equal(seeds))

		bzip2Reqs, whichReqs := readRequires(bzip2), readRequires(which)
		Expect(pc.Stage4()).To(Succeed())
		Expect(snapshot("seeds")).To(Equal(seeds))
		Expect(readRequires(bzip2)).To(Equal(bzip2Reqs))
		Expect(readRequires(which)).To(Equal(whichReqs))
	}

	BeforeEach(func() {
		target = filepath.Join(GinkgoT().TempDir(), "packages")
		Expect(os.CopyFS(target, os.DirFS("../../tests/fixtures/terragon"))).To(Succeed())
	})

	It("serializes the atoms after the seeds", func() {
		setBuild(which, "", "app-arch/bzip2", "seed/mark-base")
		runStage4()
		Expect(readRequires(bzip2)).To(Equal([]string{"seed/mark-base"}))
		Expect(readRequires(which)).To(Equal([]string{"app-arch/bzip2"}))
	})

	It("drops the seeds already available through mark-base", func() {
		setBuild(which, "", "seed/mark-stage3", "seed/mark-base")
		runStage4()
		Expect(readRequires(which)).To(Equal([]string{"seed/mark-base"}))
	})

	It("doesn't add requires to mark-stage3 with atoms without requires", func() {
		setBuild(bzip2, "")
		setBuild(which, "", "app-arch/bzip2", "seed/mark-base")
		runStage4()
		Expect(readRequires(bzip2)).To(BeEmpty())
		Expect(readRequires(which)).To(ConsistOf("app-arch/bzip2", "seed/mark-base"))
	})

	It("doesn't change mark-kits with atoms based on mark-stage3", func() {
		setBuild(bzip2, "", "seed/mark-stage3")
		setBuild(which, "", "seed/mark-stage3", "app-arch/bzip2", "seed/mark-kits")
		runStage4()
		Expect(readRequires(bzip2)).To(Equal([]string{"seed/mark-stage3"}))
		Expect(readRequires(which)).To(ConsistOf("app-arch/bzip2", "seed/mark-kits"))
	})

	It("doesn't change the seeds used through copy", func() {
		setBuild(which, "", "seed/macaroni-mark-base", "seed/mark-base")
		runStage4()
		Expect(readRequires(which)).To(ConsistOf("seed/macaroni-mark-base", "seed/mark-base"))
	})

	It("uses as root a package with image and without requires", func() {
		// The rule is valid also for packages not under seed category. Without
		// it bzip2 is serialized after which dependencies.
		setBuild(bzip2, "alpine")
		setBuild(which, "", "virtual/tool", "app-arch/bzip2")

		dir := filepath.Join(target, "virtual", "tool")
		Expect(os.MkdirAll(dir, 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "definition.yaml"),
			[]byte("name: tool\ncategory: virtual\nversion: \"1.0\"\n"), 0644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "build.yaml"),
			[]byte("image: alpine\ncopy:\n- package:\n    name: macaroni-funtoo-stage\n"+
				"    category: seed\n    version: \">=0\"\n  source: /a\n  destination: /\n"),
			0644)).To(Succeed())

		runStage4()
		Expect(readRequires(bzip2)).To(BeEmpty())
		Expect(readRequires("virtual/tool")).To(BeEmpty())
		Expect(readRequires(which)).To(ConsistOf("virtual/tool", "app-arch/bzip2"))
	})
})
