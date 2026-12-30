package tests

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
	"unicode/utf16"

	"gopkg.in/yaml.v3"
)

func TestWindowsReleaseResources(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var release struct {
		Builds []struct {
			ID    string
			Hooks struct{ Pre []string }
		}
	}
	if err := yaml.Unmarshal(config, &release); err != nil {
		t.Fatal(err)
	}
	var hook string
	for _, build := range release.Builds {
		if build.ID == "stream-deck-emulator-windows" && len(build.Hooks.Pre) == 1 {
			hook = build.Hooks.Pre[0]
		}
	}
	if hook == "" {
		t.Fatal("Windows release resource hook not found")
	}
	tmpl, err := template.New("hook").Parse(hook)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		arch    string
		machine uint16
	}{
		{"amd64", pe.IMAGE_FILE_MACHINE_AMD64},
		{"arm64", pe.IMAGE_FILE_MACHINE_ARM64},
	} {
		t.Run(tc.arch, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range map[string]string{
				"go.mod":  "module resource-test\n\ngo 1.22\n",
				"main.go": "package main\nfunc main() {}\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var command bytes.Buffer
			if err := tmpl.Execute(&command, struct {
				Arch, Version, Major, Minor, Patch string
			}{tc.arch, "2.3.4-SNAPSHOT-abcdef", "2", "3", "4"}); err != nil {
				t.Fatal(err)
			}
			args := strings.Fields(command.String())
			outputFound := false
			for i, arg := range args {
				if arg == "-o" && i+1 < len(args) {
					args[i+1] = filepath.Join(dir, "rsrc_windows_"+tc.arch+".syso")
					outputFound = true
				}
			}
			if !outputFound {
				t.Fatal("resource hook has no output argument")
			}
			run := func(cmd *exec.Cmd) {
				t.Helper()
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", cmd, err, output)
				}
			}
			generate := exec.Command(args[0], args[1:]...)
			generate.Dir = root
			run(generate)

			build := exec.Command("go", "build", "-o", "emulator.exe", ".")
			build.Dir = dir
			build.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+tc.arch, "CGO_ENABLED=0", "GOWORK=off")
			run(build)
			exe, err := pe.Open(filepath.Join(dir, "emulator.exe"))
			if err != nil {
				t.Fatal(err)
			}
			defer exe.Close()
			if exe.Machine != tc.machine {
				t.Fatalf("machine = %#x, want %#x", exe.Machine, tc.machine)
			}
			section := exe.Section(".rsrc")
			if section == nil {
				t.Fatal("missing .rsrc section")
			}
			data, err := section.Data()
			if err != nil {
				t.Fatal(err)
			}
			resource := func(kind uint32) []byte {
				t.Helper()
				result, err := findResource(data, section.VirtualAddress, kind)
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			manifest := string(resource(24))
			for _, text := range []string{`level="asInvoker"`, `uiAccess="false"`, ">system</dpiAwareness>", "{35138b9a-5d96-4fbd-8e2d-a2440225f93a}"} {
				if !strings.Contains(manifest, text) {
					t.Errorf("manifest missing %q", text)
				}
			}
			icon := resource(14)
			if len(icon) < 6+5*14 || binary.LittleEndian.Uint16(icon[4:6]) != 5 {
				t.Fatal("icon group does not contain all five sizes")
			}
			sizes := map[byte]bool{0: false, 16: false, 32: false, 48: false, 64: false}
			for i := 0; i < 5; i++ {
				width, height := icon[6+i*14], icon[7+i*14]
				if _, ok := sizes[width]; !ok || width != height {
					t.Errorf("unexpected icon dimensions %dx%d", width, height)
				} else {
					sizes[width] = true
				}
			}
			for size, found := range sizes {
				if !found {
					t.Errorf("icon size %d missing (0 means 256)", size)
				}
			}
			if len(resource(3)) == 0 {
				t.Error("missing icon image")
			}
			version := resource(16)
			for _, text := range []string{"2.3.4-SNAPSHOT-abcdef", "Stream Deck Emulator", "Copyright © 2026"} {
				if !bytes.Contains(version, utf16Bytes(text)) {
					t.Errorf("version resource missing %q", text)
				}
			}
			fixed := bytes.Index(version, []byte{0xbd, 0x04, 0xef, 0xfe})
			if fixed < 0 || len(version)-fixed < 24 {
				t.Fatal("missing fixed version information")
			}
			for _, offset := range []int{8, 16} {
				ms := binary.LittleEndian.Uint32(version[fixed+offset:])
				ls := binary.LittleEndian.Uint32(version[fixed+offset+4:])
				if ms != 2<<16|3 || ls != 4<<16 {
					t.Errorf("fixed version = %#x %#x, want 2.3.4.0", ms, ls)
				}
			}
		})
	}
}

func TestReleaseVersionFlags(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var release struct {
		Builds []struct {
			ID      string
			Ldflags []string
		}
	}
	if err := yaml.Unmarshal(config, &release); err != nil {
		t.Fatal(err)
	}
	var flags []string
	values := struct{ Version, ShortCommit, Date string }{"2.3.4", "abcdef0", "2026-01-02T03:04:05Z"}
	for _, build := range release.Builds {
		if build.ID != "stream-deck-emulator-windows" {
			continue
		}
		for _, flag := range build.Ldflags {
			tmpl, err := template.New("ldflag").Parse(flag)
			if err != nil {
				t.Fatal(err)
			}
			var rendered bytes.Buffer
			if err := tmpl.Execute(&rendered, values); err != nil {
				t.Fatal(err)
			}
			flags = append(flags, rendered.String())
		}
	}
	if len(flags) == 0 {
		t.Fatal("Windows release linker flags not found")
	}
	binaryPath := filepath.Join(t.TempDir(), "emulator.exe")
	build := exec.Command("go", "build", "-ldflags", strings.Join(flags, " "), "-o", binaryPath, "./cmd/emulator")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	output, err := exec.Command(binaryPath, "-version").CombinedOutput()
	if err != nil {
		t.Fatalf("version: %v\n%s", err, output)
	}
	want := "stream-deck-emulator 2.3.4 (commit abcdef0, built 2026-01-02T03:04:05Z)"
	if strings.TrimSpace(string(output)) != want {
		t.Errorf("version = %q, want %q", output, want)
	}
}

func utf16Bytes(s string) []byte {
	var out []byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, c)
	}
	return out
}

func findResource(data []byte, base, kind uint32) ([]byte, error) {
	read := func(offset uint32) (uint32, error) {
		if uint64(offset)+4 > uint64(len(data)) {
			return 0, fmt.Errorf("resource offset %#x out of bounds", offset)
		}
		return binary.LittleEndian.Uint32(data[offset:]), nil
	}
	dir := uint32(0)
	for level := 0; level < 3; level++ {
		if uint64(dir)+16 > uint64(len(data)) {
			return nil, fmt.Errorf("resource directory out of bounds")
		}
		count := int(binary.LittleEndian.Uint16(data[dir+12:])) + int(binary.LittleEndian.Uint16(data[dir+14:]))
		found := false
		for i := 0; i < count; i++ {
			entry := dir + 16 + uint32(i)*8
			id, err := read(entry)
			if err != nil {
				return nil, err
			}
			target, err := read(entry + 4)
			if err != nil {
				return nil, err
			}
			if level == 0 && id != kind {
				continue
			}
			if level < 2 && target&0x80000000 == 0 {
				return nil, fmt.Errorf("resource directory expected")
			}
			dir = target &^ 0x80000000
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("resource type %d not found", kind)
		}
	}
	rva, err := read(dir)
	if err != nil {
		return nil, err
	}
	size, err := read(dir + 4)
	if err != nil {
		return nil, err
	}
	if rva < base || uint64(rva-base)+uint64(size) > uint64(len(data)) {
		return nil, fmt.Errorf("resource data out of bounds")
	}
	return data[rva-base : rva-base+size], nil
}
