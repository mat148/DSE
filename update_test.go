package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseIntegrity(t *testing.T) {
	data := "sample"
	q := ghCheck{"sample", "Sample", "https://github.com/example/sample", "1.0.0"}
	g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
		switch r.URL.Path {
		case "/repos/example/sample/releases":
			return ghReply(fmt.Sprintf(`[{"tag_name":"v1.1.0","assets":[{"id":12,"name":"sample.zip","size":6,"digest":"sha256:%s"}]}]`, hashCore([]byte("sample"))))
		case "/repos/example/sample/releases/assets/12":
			if r.Header.Get("Accept") != "application/octet-stream" {
				t.Fatal("missing binary header")
			}
			return ghReply(data)
		default:
			t.Fatal(r.URL.Path)
			return nil
		}
	})}
	if _, e := g.download(context.Background(), q, "1.1.0"); e != nil {
		t.Fatal(e)
	}
	for _, data = range []string{"sampl", "tamper", "sample!"} {
		if _, e := g.download(context.Background(), q, "1.1.0"); e == nil {
			t.Fatal("accepted changed download")
		}
	}
	data = "sample"
	if _, e := g.download(context.Background(), q, "1.0.1"); e == nil {
		t.Fatal("release changed")
	}
	q.id = ""
	if _, e := g.download(context.Background(), q, "1.1.0"); e == nil {
		t.Fatal("accepted third-party core")
	}
}
func TestCoreRollback(t *testing.T) {
	for _, failure := range []string{"", "MODDING.md", ".bundled.json", "DSE.exe"} {
		t.Run("replace-"+failure, func(t *testing.T) {
			d := t.TempDir()
			for _, n := range []string{"Licenses", "Mods", "Data"} {
				if e := os.Mkdir(filepath.Join(d, n), 0700); e != nil {
					t.Fatal(e)
				}
			}
			old := map[string]string{}
			next := map[string][]byte{}
			for _, n := range append(append([]string{}, coreNames...), "Data/state", "Mods/local.zip") {
				if e := writeNew(filepath.Join(d, n), []byte("old")); e != nil {
					t.Fatal(e)
				}
				old[n] = hashCore([]byte("old"))
				next[n] = []byte("new")
			}
			if e := atomicJSON(filepath.Join(d, ".bundled.json"), old); e != nil {
				t.Fatal(e)
			}
			backup, e := replaceCore(d, next, func(src, dst string) error {
				if dst == filepath.Join(d, failure) {
					return errors.New("simulated replacement failure")
				}
				return os.Rename(src, dst)
			})
			if (e == nil) != (failure == "") {
				t.Fatal("unexpected result", e)
			}
			for n := range old {
				b, e := os.ReadFile(filepath.Join(d, n))
				want := "old"
				if failure == "" && !strings.Contains(n, "state") && !strings.Contains(n, "local.zip") {
					want = "new"
					orig, e := os.ReadFile(filepath.Join(backup, n))
					if e != nil || string(orig) != "old" {
						t.Fatal("backup", n, e)
					}
				}
				if e != nil || string(b) != want {
					t.Fatal(n, string(b), e)
				}
			}
			b, _ := os.ReadFile(filepath.Join(d, ".bundled.json"))
			if bytes.Contains(b, []byte(`"base"`)) != (failure == "") {
				t.Fatal("wrong bundle record")
			}
		})
	}
}
func TestModIdentity(t *testing.T) {
	q := ghCheck{"test", "Test", "https://github.com/example/test", "1.0.0"}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("dse.json")
	fmt.Fprint(w, `{"id":"test","name":"Test","api":1,"version":"1.1.0","author":"example","url":"https://github.com/example/test"}`)
	w, _ = z.Create("main.lua")
	fmt.Fprint(w, "-- sample")
	z.Close()
	if _, e := validatedMod(q, "1.1.0", buf.Bytes()); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*ghCheck){func(x *ghCheck) { x.id = "other" }, func(x *ghCheck) { x.repo += "2" }, func(x *ghCheck) { x.version = "2.0.0" }} {
		x := q
		change(&x)
		if _, e := validatedMod(x, "1.1.0", buf.Bytes()); e == nil {
			t.Fatal("accepted incompatible replacement")
		}
	}
	if _, e := validatedMod(q, "1.2.0", buf.Bytes()); e == nil {
		t.Fatal("accepted mismatched manifest")
	}
}
