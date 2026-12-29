// Build a portable DSE release on a host with Go 1.25+.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const product = "DSE-0.38.0-alpha.2-win-x86"
const folder = "DSE 0.38.0"

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(name string) []byte { b, e := os.ReadFile(name); must(e); return b }
func write(name string, data []byte) {
	must(os.MkdirAll(filepath.Dir(name), 0755))
	must(os.WriteFile(name, data, 0644))
}
func run(dir string, windows bool, params ...string) {
	cmd := exec.Command("go", params...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if windows {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=0", "GOARCH=386", "GOOS=windows")
	}
	must(cmd.Run())
}
func mark(file string, n int) {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for x := 0; x < n; x++ {
		for y := 0; y < n; y++ {
			i, j := x*16/n, y*16/n
			c := color.RGBA{27, 52, 66, 255}
			if i >= 1 && i < 15 && j >= 1 && j < 15 {
				c = color.RGBA{18, 105, 83, 255}
			}
			if i >= 2 && i < 14 && j >= 2 && j < 14 && (i-2)/4+(j-2)/4 == 2 && (i-2)%4 < 3 && (j-2)%4 >= 1 {
				c = color.RGBA{255, 206, 123, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	must(png.Encode(&b, img))
	write(file, b.Bytes())
}
func archive(files map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)}
		f.SetMode(0644)
		w, e := z.CreateHeader(f)
		must(e)
		_, e = w.Write(files[name])
		must(e)
	}
	must(z.Close())
	return b.Bytes()
}
func windowsText(file string) []byte {
	s := strings.ReplaceAll(string(read(file)), "\r\n", "\n")
	return []byte(strings.ReplaceAll(s, "\n", "\r\n"))
}
func build(dir string) string {
	// Compile from an allowlist, keeping build resources out of legacy binaries.
	for _, name := range []string{"go.mod", "go.sum", "art/bookcases/bookshelf-raised.png"} {
		write(filepath.Join(dir, name), read(name))
	}
	src, e := filepath.Glob("*.go")
	must(e)
	for _, name := range src {
		if !strings.HasSuffix(name, "_test.go") {
			write(filepath.Join(dir, name), read(name))
		}
	}
	write(filepath.Join(dir, "winres.json"), read("packaging/winres.json"))
	mark(filepath.Join(dir, "icon.png"), 256)
	mark(filepath.Join(dir, "icon16.png"), 16)
	run(dir, false, "run", "github.com/tc-hib/go-winres@v0.3.3", "make", "--in", "winres.json", "--arch", "386")
	run(dir, true, "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-tags", "events alpha", "-ldflags=-s -w -H=windowsgui", "-o", "DSE.exe", ".")
	bin := filepath.Join(dir, "DSE.exe")
	f, e := pe.Open(bin)
	must(e)
	defer f.Close()
	if f.Machine != pe.IMAGE_FILE_MACHINE_I386 || f.OptionalHeader.(*pe.OptionalHeader32).Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || f.Section(".rsrc") == nil {
		panic("wrong Windows target")
	}
	fmt.Printf("Windows GUI x86 with resources, %d bytes\n", len(read(bin)))
	return bin
}
func main() {
	must(os.MkdirAll("dist", 0755))
	dir, e := os.MkdirTemp("dist", ".alpha-build-")
	must(e)
	defer os.RemoveAll(dir)
	dir, e = filepath.Abs(dir)
	must(e)
	bin := build(dir)
	files := map[string][]byte{
		"DSE.exe": read(bin), "START HERE.txt": windowsText("docs/START HERE.txt"),
		"MODDING.md":           windowsText("docs/MODDING.md"),
		"Licenses/x-text.txt":  windowsText("licenses/x-text.txt"),
		"Licenses/x-image.txt": windowsText("licenses/x-image.txt"),
		"Licenses/golua.txt":   windowsText("licenses/golua.txt"),
		"Licenses/Go.txt":      windowsText(filepath.Join(runtime.GOROOT(), "LICENSE")),
		"Licenses/Notices.txt": windowsText("licenses/Notices.txt"),
	}
	for _, part := range []string{"main.lua", "README.md", "dse.json"} {
		files["Mods/trail-counter/"+part] = read("examples/starter/" + part)
	}
	full := map[string][]byte{}
	for name, b := range files {
		full[folder+"/"+name] = b
	}
	release(product+".zip", archive(full))
}
func release(name string, data []byte) {
	file := filepath.Join("dist", name)
	write(file, data)
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
	write(file+".sha256", []byte(sum))
	fmt.Print(sum)
}
