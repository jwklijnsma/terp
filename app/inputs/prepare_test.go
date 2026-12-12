package inputs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jwklijnsma/terp/app/jobs"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	if err := os.WriteFile(path, buf.Bytes(), 0o640); err != nil {
		t.Fatal(err)
	}
}

func writeTarGz(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gw.Close()
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	_ = os.WriteFile(path, buf.Bytes(), 0o640)
}

func uploadJob(name string) jobs.Job {
	return jobs.Job{Input: jobs.UserInput{Kind: "upload", Filename: name}}
}

func TestUnpackZipUsesSingleTopFolder(t *testing.T) {
	work := t.TempDir()
	writeZip(t, filepath.Join(work, UploadName, "repo.zip"), map[string]string{
		"myrepo/site.yml":            "- hosts: all\n",
		"myrepo/roles/web/tasks.yml": "- debug: msg=hi\n",
	})
	p := &Preparer{}
	in, err := p.Prepare(context.Background(), uploadJob("repo.zip"), work, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(in.Path) != "myrepo" {
		t.Fatalf("path = %s, want the myrepo folder", in.Path)
	}
	if _, err := os.Stat(filepath.Join(in.Path, "roles/web/tasks.yml")); err != nil {
		t.Fatal(err)
	}
}

func TestZipSlipRefused(t *testing.T) {
	for _, evil := range []string{"../escape.txt", "a/../../escape.txt", "/abs.txt"} {
		work := t.TempDir()
		writeZip(t, filepath.Join(work, UploadName, "evil.zip"), map[string]string{evil: "x"})
		_, err := (&Preparer{}).Prepare(context.Background(), uploadJob("evil.zip"), work, &bytes.Buffer{})
		if err == nil {
			t.Errorf("%q: zip slip was not refused", evil)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(work), "escape.txt")); err == nil {
			t.Fatalf("%q: a file was written outside the folder", evil)
		}
	}
}

func TestTarSlipRefused(t *testing.T) {
	work := t.TempDir()
	writeTarGz(t, filepath.Join(work, UploadName, "evil.tar.gz"), map[string]string{"../../escape.txt": "x"})
	if _, err := (&Preparer{}).Prepare(context.Background(), uploadJob("evil.tar.gz"), work, &bytes.Buffer{}); err == nil {
		t.Fatal("tar slip was not refused")
	}
}

func TestUnpackTarGz(t *testing.T) {
	work := t.TempDir()
	writeTarGz(t, filepath.Join(work, UploadName, "c.tgz"), map[string]string{"Chart.yaml": "name: c\n", "values.yaml": "a: 1\n"})
	in, err := (&Preparer{}).Prepare(context.Background(), uploadJob("c.tgz"), work, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(in.Path, "Chart.yaml")); err != nil {
		t.Fatal(err)
	}
}

func TestZipBombLimits(t *testing.T) {
	work := t.TempDir()
	writeZip(t, filepath.Join(work, UploadName, "big.zip"), map[string]string{"a": strings.Repeat("x", 5000)})
	p := &Preparer{Limits: Limits{MaxFiles: 10, MaxBytes: 1000}}
	_, err := p.Prepare(context.Background(), uploadJob("big.zip"), work, &bytes.Buffer{})
	if !errors.Is(err, ErrTooBig) {
		t.Fatalf("want ErrTooBig, got %v", err)
	}

	work = t.TempDir()
	many := map[string]string{}
	for i := 0; i < 20; i++ {
		many[string(rune('a'+i))+".txt"] = "x"
	}
	writeZip(t, filepath.Join(work, UploadName, "many.zip"), many)
	if _, err := p.Prepare(context.Background(), uploadJob("many.zip"), work, &bytes.Buffer{}); err == nil {
		t.Fatal("too many files should be refused")
	}
}

func TestSingleFileUpload(t *testing.T) {
	work := t.TempDir()
	_ = os.MkdirAll(filepath.Join(work, UploadName), 0o750)
	_ = os.WriteFile(filepath.Join(work, UploadName, "app.log"), []byte("ERROR boom"), 0o640)
	in, err := (&Preparer{}).Prepare(context.Background(), uploadJob("app.log"), work, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(in.Path, "app.log")); string(b) != "ERROR boom" {
		t.Fatalf("file not copied: %q", b)
	}
}

func TestResolveRepoPath(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "infra", "roles"), 0o750)
	outside := t.TempDir()
	_ = os.Symlink(outside, filepath.Join(root, "sneaky"))

	if p, err := ResolveRepoPath(root, "infra/roles"); err != nil || !strings.HasSuffix(p, "infra/roles") {
		t.Fatalf("good path: %s %v", p, err)
	}
	// "../" is cleaned to stay inside the root, so it resolves to the root itself
	if p, err := ResolveRepoPath(root, "../../etc"); err == nil && !strings.HasPrefix(p, root) {
		t.Fatalf("../ escaped: %s", p)
	}
	for _, bad := range []string{"/etc", "sneaky", "does-not-exist"} {
		if _, err := ResolveRepoPath(root, bad); err == nil {
			t.Errorf("ResolveRepoPath(%q) should fail", bad)
		}
	}
	if _, err := ResolveRepoPath("", "x"); err == nil {
		t.Error("paths must be off without TERP_REPOS_DIR")
	}
}

func TestValidators(t *testing.T) {
	for _, ok := range []string{"https://github.com/jwklijnsma/example.git", "https://gitlab.example.com/group/sub/project"} {
		if err := ValidateGitURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://github.com/x/y", "git@github.com:x/y.git", "https://user:pw@github.com/x/y", "file:///etc", "ext::sh -c touch% /tmp/pwned", "https://github.com/x y"} {
		if err := ValidateGitURL(bad); err == nil {
			t.Errorf("ValidateGitURL(%q) should fail", bad)
		}
	}
	for _, bad := range []string{"--upload-pack=x", "a..b", "-x"} {
		if err := ValidateRef(bad); err == nil {
			t.Errorf("ValidateRef(%q) should fail", bad)
		}
	}
	if err := ValidateRef("release/1.2"); err != nil {
		t.Error(err)
	}

	nets, err := ParseNetworks([]string{"192.168.1.0/24", " 10.0.0.5/32 "})
	if err != nil || nets[1] != "10.0.0.5/32" {
		t.Fatalf("networks: %v %v", nets, err)
	}
	for _, bad := range [][]string{nil, {"192.168.1.0"}, {"10.0.0.0/8"}, {"0.0.0.0/0"}} {
		if _, err := ParseNetworks(bad); err == nil {
			t.Errorf("ParseNetworks(%v) should fail", bad)
		}
	}

	if err := ValidatePR("github", "jwklijnsma/example", 12); err != nil {
		t.Error(err)
	}
	if err := ValidatePR("gitlab", "group/sub/project", 3); err != nil {
		t.Error(err)
	}
	for _, c := range []struct {
		f, r string
		n    int
	}{{"bitbucket", "a/b", 1}, {"github", "noslash", 1}, {"github", "a/../b", 1}, {"github", "a/b", 0}} {
		if err := ValidatePR(c.f, c.r, c.n); err == nil {
			t.Errorf("ValidatePR(%v) should fail", c)
		}
	}
}

func TestSafeName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		"C:\\x\\repo.zip":  "repo.zip",
		"my repo (1).zip":  "my_repo_1_.zip",
		"":                 "upload",
		"...":              "upload",
		".hidden":          "hidden",
	}
	for in, want := range cases {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}
