// Command package-release builds and archives the CLI for Linux and Windows.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

var versionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 || !versionPattern.MatchString(os.Args[1]) {
		log.Fatal("usage: go run ./cmd/package-release vMAJOR.MINOR.PATCH")
	}
	if err := packageRelease(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func packageRelease(version string) error {
	dist := filepath.Join("dist", version)
	if err := os.MkdirAll(dist, 0o755); err != nil {
		return err
	}

	for _, target := range []struct {
		goos, binary, extension string
	}{
		{"linux", "keepassxc-proxy-go", ".tar.gz"},
		{"windows", "keepassxc-proxy-go.exe", ".zip"},
	} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := fmt.Sprintf("keepassxc-proxy-go_%s_%s_%s%s", version, target.goos, arch, target.extension)
			output := filepath.Join(dist, name)
			if err := buildArchive(output, target.goos, arch, target.binary); err != nil {
				return fmt.Errorf("%s/%s: %w", target.goos, arch, err)
			}
			fmt.Println(output)
		}
	}
	return nil
}

func buildArchive(output, goos, goarch, binary string) error {
	dir := filepath.Dir(output)
	// Retain the executable suffix for Windows builds.
	staging, err := os.MkdirTemp(dir, ".package-")
	if err != nil {
		return err
	}
	defer os.Remove(staging)
	binaryPath := filepath.Join(staging, binary)
	defer os.Remove(binaryPath)

	build := exec.Command("go", "build", "-trimpath", "-o", binaryPath, "./cmd/keepassxc-proxy-go")
	build.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build CLI: %w", err)
	}

	executable, err := os.Open(binaryPath)
	if err != nil {
		return err
	}
	defer executable.Close()

	archive, err := os.Create(filepath.Join(staging, filepath.Base(output)))
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())

	writeErr := writeArchive(archive, executable, binary, goos)
	if err := errors.Join(writeErr, archive.Close()); err != nil {
		return fmt.Errorf("write archive: %w", err)
	}
	return os.Rename(archive.Name(), output)
}

func writeArchive(dst io.Writer, executable *os.File, name, goos string) error {
	if goos == "windows" {
		writer := zip.NewWriter(dst)
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0o755)
		entry, err := writer.CreateHeader(header)
		if err == nil {
			_, err = io.Copy(entry, executable)
		}
		return errors.Join(err, writer.Close())
	}

	info, err := executable.Stat()
	if err != nil {
		return err
	}
	compressed := gzip.NewWriter(dst)
	writer := tar.NewWriter(compressed)
	err = writer.WriteHeader(&tar.Header{
		Name:     name,
		Typeflag: tar.TypeReg,
		Mode:     0o755,
		Size:     info.Size(),
	})
	if err == nil {
		_, err = io.Copy(writer, executable)
	}
	return errors.Join(err, writer.Close(), compressed.Close())
}
