/*
Copyright © 2021-2026 Macaroni OS Linux
See AUTHORS and LICENSE for the license details and contributors.
*/
package portage

import (
	"compress/bzip2"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	gentoo "github.com/geaaru/pkgs-checker/pkg/gentoo"
	tarf "github.com/geaaru/tar-formers/pkg/executor"
	tarf_specs "github.com/geaaru/tar-formers/pkg/specs"
	. "github.com/macaroni-os/anise/pkg/logger"
)

// Retrieve the metadata of the installed package from the
// Portage database (/var/db/pkg) of the rootfs.
func GetInstalledPackage(rootfs, pkg string) (*gentoo.PortageMetaData, error) {
	gp, err := gentoo.ParsePackageStr(pkg)
	if err != nil {
		return nil, fmt.Errorf("invalid package %s: %s", pkg, err.Error())
	}

	// Without an explicit slot ParsePackageStr returns the slot 0.
	withSlot := strings.Contains(strings.Split(pkg, "::")[0], ":")
	slot := strings.Split(gp.Slot, "/")[0]

	opts := &gentoo.PortageUseParseOpts{
		UseFilters:      []string{},
		Categories:      []string{gp.Category},
		Packages:        []string{},
		WithEnvironment: true,
	}

	pkgs, err := gentoo.ParseMetadataDir(filepath.Join(rootfs, "var/db/pkg"), opts)
	if err != nil {
		return nil, err
	}

	matches := []*gentoo.PortageMetaData{}
	for _, p := range pkgs {
		if p.Name != gp.Name {
			continue
		}

		// Ignore sub-slot
		if withSlot && strings.Split(p.Slot, "/")[0] != slot {
			continue
		}

		if gp.Version != "" {
			selector := *gp
			selector.Slot = ""
			admitted, _ := selector.Admit(p.GentooPackage)
			if !admitted {
				continue
			}
		}

		matches = append(matches, p)
	}

	if len(matches) > 1 && !withSlot {
		// With multiple slots installed I use the slot 0.
		pkgsSlot0 := []*gentoo.PortageMetaData{}
		for _, p := range matches {
			if strings.Split(p.Slot, "/")[0] == "0" {
				pkgsSlot0 = append(pkgsSlot0, p)
			}
		}
		matches = pkgsSlot0
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no installed package found for %s", pkg)
	}

	if len(matches) > 1 {
		return nil, fmt.Errorf("multiple installed packages found for %s", pkg)
	}

	return matches[0], nil
}

// Copy the files of the installed package (CONTENTS) from
// the rootfs to the target directory.
func PackPackageFiles(meta *gentoo.PortageMetaData, rootfs, targetDir string, ignoreErrors bool) error {

	for _, e := range meta.CONTENTS {
		err := copyContentElem(e, rootfs, targetDir)
		if err != nil {
			if !ignoreErrors {
				return fmt.Errorf("[%s] error on copy %s: %s",
					meta.GetPackageName(), e.File, err.Error())
			}

			Warning(fmt.Sprintf("[%s] Ignoring error on copy %s: %s",
				meta.GetPackageName(), e.File, err.Error()))
		}
	}

	return nil
}

// Copy the files of the installed package with the old process: create
// the binary package with quickpkg and extract it to the target directory.
func QuickpkgPackageFiles(meta *gentoo.PortageMetaData, rootfs, pkgdir, targetDir string,
	ignoreErrors bool) error {

	atom := fmt.Sprintf("=%s/%s", meta.Category, meta.GetPF())
	cmd := exec.Command("quickpkg", "--include-config=y", atom)
	// Ensure to create the tbz2 file in the expected path.
	cmd.Env = append(os.Environ(),
		"ROOT="+rootfs,
		"PKGDIR="+pkgdir,
		"BINPKG_FORMAT=xpak",
		"FEATURES=-binpkg-multi-instance",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("[%s] error on run quickpkg: %s", atom, err.Error())
	}

	tbz2 := filepath.Join(pkgdir, meta.Category, meta.GetPF()+".tbz2")
	defer os.Remove(tbz2)

	tmpdir, err := os.MkdirTemp("", "anise-portage-pack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpdir)

	file, err := os.Open(tbz2)
	if err != nil {
		return err
	}
	defer file.Close()

	// The tbz2 file is a tar.bz2 with the xpak data at the end that
	// is ignored by the tar reader.
	config := tarf_specs.NewConfig(nil)
	err = config.Unmarshal()
	if err != nil {
		return err
	}

	spec := tarf_specs.NewSpecFile()
	spec.SameOwner = os.Geteuid() == 0
	spec.SameChtimes = true

	tarformers := tarf.NewTarFormers(config)
	tarformers.SetReader(bzip2.NewReader(file))

	err = tarformers.RunTask(spec, tmpdir)
	if err != nil {
		return fmt.Errorf("[%s] error on extract %s: %s", atom, tbz2, err.Error())
	}

	// Using the extracted files as rootfs I maintain the same
	// management of the existing files.
	return PackPackageFiles(meta, tmpdir, targetDir, ignoreErrors)
}

func copyContentElem(e gentoo.PortageContentElem, rootfs, targetDir string) error {
	source := filepath.Join(rootfs, e.File)
	target := filepath.Join(targetDir, e.File)

	info, err := os.Lstat(source)
	if err != nil {
		if os.IsNotExist(err) {
			Warning(fmt.Sprintf("File %s not found. Skipped.", e.File))
			return nil
		}
		return err
	}

	err = os.MkdirAll(filepath.Dir(target), 0755)
	if err != nil {
		return err
	}

	switch e.Type {
	case "dir":
		// The directory could be a symlink on the rootfs (ex. /lib -> lib64).
		info, err = os.Stat(source)
		if err != nil {
			return err
		}

		err = os.MkdirAll(target, 0755)
		if err != nil {
			return err
		}

	case "sym":
		link, err := os.Readlink(source)
		if err != nil {
			return err
		}

		err = removeTarget(target)
		if err != nil {
			return err
		}

		err = os.Symlink(link, target)
		if err != nil {
			return err
		}

	case "obj":
		err = removeTarget(target)
		if err != nil {
			return err
		}

		err = copyFile(source, target)
		if err != nil {
			return err
		}

	default:
		return fmt.Errorf("unsupported type %s", e.Type)
	}

	// Ensure to maintain the owner of the file when executed as root.
	if os.Geteuid() == 0 {
		stat := info.Sys().(*syscall.Stat_t)
		err = os.Lchown(target, int(stat.Uid), int(stat.Gid))
		if err != nil {
			return err
		}
	}

	if e.Type == "sym" {
		return nil
	}

	err = os.Chmod(target,
		info.Mode()&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky))
	if err != nil {
		return err
	}

	if e.Type == "obj" {
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	}

	return nil
}

// Remove the existing file or symlink before create it again.
// In this way I avoid to write the file through an existing symlink.
func removeTarget(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	if info.IsDir() {
		return fmt.Errorf("directory %s already exists", target)
	}

	return os.Remove(target)
}

func copyFile(source, target string) error {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	_, err = io.Copy(dst, src)
	if err != nil {
		dst.Close()
		return err
	}

	return dst.Close()
}
