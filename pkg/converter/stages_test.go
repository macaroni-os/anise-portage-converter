/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package converter_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
	. "github.com/macaroni-os/anise-portage-converter/pkg/converter"
	"github.com/macaroni-os/anise-portage-converter/pkg/specs"
	"github.com/macaroni-os/anise/pkg/v2/render"
	"github.com/macaroni-os/anise/pkg/v2/tree"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Converter", func() {
	It("resolves and updates each version separately in Stage3 and Stage4", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "generated")
		input := filepath.Join(root, "input")
		pc := NewPortageConverter(target, "")
		pc.Specs = &specs.PortageConverterSpecs{}
		pc.TreePaths = []string{input}
		pc.RenderEngine = render.NewRenderEngine(pc.Config)

		require := func(name, version string) string {
			return fmt.Sprintf("  - name: %s\n    category: dev-libs\n    version: %q\n", name, version)
		}
		writePackage := func(root, name, version, runtime, build string) string {
			dir := filepath.Join(root, "dev-libs", name, version)
			Expect(os.MkdirAll(dir, 0755)).To(Succeed())
			definition := fmt.Sprintf("name: %s\ncategory: dev-libs\nversion: %q\n", name, version)
			if runtime != "" {
				definition += "requires:\n" + runtime
			}
			Expect(os.WriteFile(filepath.Join(dir, "definition.yaml"), []byte(definition), 0644)).To(Succeed())
			// The packages with an image and without requires are not serialized.
			buildFile := ""
			if root == input {
				buildFile = "image: busybox\n"
			}
			if build != "" {
				buildFile += "requires:\n" + build
			}
			Expect(os.WriteFile(filepath.Join(dir, "build.yaml"), []byte(buildFile), 0644)).To(Succeed())
			return dir
		}
		readRequires := func(dir, file string) []string {
			pkg, err := tree.ReadDefinitionFile(filepath.Join(dir, file))
			Expect(err).NotTo(HaveOccurred())
			reqs := []string{}
			for _, dep := range pkg.GetRequires() {
				reqs = append(reqs, dep.Name+"@"+dep.Version)
			}
			return reqs
		}

		leaf := require("a-leaf", ">=0")
		writePackage(input, "a-leaf", "1.0", "", "")
		writePackage(target, "middle", "1.0", "", leaf)
		writePackage(target, "z-bridge", "1.0", leaf, require("middle", ">=0"))
		writePackage(target, "z-bridge", "2.0", "", "")

		for _, fixture := range []struct{ version, bridge string }{
			{"1.0", "=1.0"}, {"2.0", "=2.0"}, {"3.0", ">=0"},
		} {
			deps := require("z-bridge", fixture.bridge) + leaf
			dir := writePackage(target, "example", fixture.version, deps, deps)
			pc.Solutions = append(pc.Solutions, &specs.PortageSolution{
				Package: gentoo.GentooPackage{
					Name: "example", Category: "dev-libs", Slot: "0", Version: fixture.version,
				},
				PackageDir: dir,
				Labels:     map[string]string{},
			})
		}

		// Two independent dependencies of the target tree.
		writePackage(target, "dep-a", "1.0", "", "")
		writePackage(target, "dep-b", "1.0", "", "")
		chainDeps := require("dep-a", ">=0") + require("dep-b", ">=0")
		chainDir := writePackage(target, "chain", "1.0", chainDeps, chainDeps)
		pc.Solutions = append(pc.Solutions, &specs.PortageSolution{
			Package: gentoo.GentooPackage{
				Name: "chain", Category: "dev-libs", Slot: "0", Version: "1.0",
			},
			PackageDir: chainDir,
			Labels:     map[string]string{},
		})

		Expect(pc.Stage2()).To(Succeed())
		Expect(pc.Stage3()).To(Succeed())
		Expect(readRequires(pc.Solutions[0].PackageDir, "definition.yaml")).To(Equal([]string{"z-bridge@=1.0"}))
		Expect(readRequires(pc.Solutions[1].PackageDir, "definition.yaml")).To(Equal([]string{"z-bridge@=2.0", "a-leaf@>=0"}))
		Expect(readRequires(pc.Solutions[2].PackageDir, "definition.yaml")).To(Equal([]string{"z-bridge@>=0", "a-leaf@>=0"}))

		Expect(pc.Stage4()).To(Succeed())
		// Every package requires only the previous package of the chain.
		Expect(readRequires(pc.Solutions[0].PackageDir, "build.yaml")).To(Equal([]string{"z-bridge@=1.0"}))
		Expect(readRequires(pc.Solutions[1].PackageDir, "build.yaml")).To(Equal([]string{"z-bridge@=2.0"}))
		Expect(readRequires(pc.Solutions[2].PackageDir, "build.yaml")).To(Equal([]string{"z-bridge@>=0"}))
		// a-leaf is not in the target tree: z-bridge 2.0 is serialized on it.
		Expect(readRequires(filepath.Join(target, "dev-libs", "z-bridge", "2.0"), "build.yaml")).To(Equal([]string{"a-leaf@>=0"}))
		// z-bridge 1.0 and middle were already a chain.
		Expect(readRequires(filepath.Join(target, "dev-libs", "z-bridge", "1.0"), "build.yaml")).To(Equal([]string{"middle@>=0"}))
		Expect(readRequires(filepath.Join(target, "dev-libs", "middle", "1.0"), "build.yaml")).To(Equal([]string{"a-leaf@>=0"}))

		// The independent dependencies are serialized: chain -> X -> Y.
		chainReqs := readRequires(chainDir, "build.yaml")
		Expect(chainReqs).To(HaveLen(1))
		first := strings.Split(chainReqs[0], "@")[0]
		second := map[string]string{"dep-a": "dep-b", "dep-b": "dep-a"}[first]
		Expect(second).NotTo(BeEmpty())
		Expect(readRequires(filepath.Join(target, "dev-libs", first, "1.0"), "build.yaml")).To(Equal([]string{second + "@>=0"}))
		Expect(readRequires(filepath.Join(target, "dev-libs", second, "1.0"), "build.yaml")).To(BeEmpty())

		// A new execution doesn't change the chains.
		Expect(pc.Stage4()).To(Succeed())
		Expect(readRequires(chainDir, "build.yaml")).To(Equal(chainReqs))
		Expect(readRequires(pc.Solutions[1].PackageDir, "build.yaml")).To(Equal([]string{"z-bridge@=2.0"}))
		Expect(readRequires(filepath.Join(target, "dev-libs", first, "1.0"), "build.yaml")).To(Equal([]string{second + "@>=0"}))
	})
})
