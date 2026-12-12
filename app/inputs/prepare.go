// Package inputs turns what a user gave (an upload, a git URL, a path, text...) into
// a folder or value an engine can use. Everything here treats input as hostile:
// archives can't write outside their folder, paths can't leave TERP_REPOS_DIR, and
// only https git URLs are cloned.
package inputs

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/app/jobs"
)

// Limits for unpacking archives.
type Limits struct {
	MaxFiles int
	MaxBytes int64
}

// DefaultLimits are generous for repos and still stop zip bombs.
var DefaultLimits = Limits{MaxFiles: 50000, MaxBytes: 2 << 30}

// Preparer implements jobs.Preparer.
type Preparer struct {
	ReposDir string
	Git      string // git binary
	Limits   Limits
}

// UploadName is the folder (inside the job's work dir) where the HTTP layer saves an
// upload before the job runs.
const UploadName = "upload"

// Prepare implements jobs.Preparer.
func (p *Preparer) Prepare(ctx context.Context, j jobs.Job, workDir string, log io.Writer) (engines.Input, error) {
	in := j.Input
	out := engines.Input{Kind: in.Kind}
	src := filepath.Join(workDir, "src")
	switch in.Kind {
	case engines.InputUpload:
		name := SafeName(in.Filename)
		path, err := p.unpack(filepath.Join(workDir, UploadName, name), src)
		if err != nil {
			return out, err
		}
		fmt.Fprintf(log, "terp: unpacked %s\n", name)
		out.Path = path
	case engines.InputGit:
		if err := p.clone(ctx, in.URL, in.Ref, src, log); err != nil {
			return out, err
		}
		out.Path = src
	case engines.InputPath:
		path, err := ResolveRepoPath(p.ReposDir, in.Path)
		if err != nil {
			return out, err
		}
		out.Path = path
	case engines.InputText:
		if err := os.MkdirAll(src, 0o750); err != nil {
			return out, err
		}
		name := SafeName(in.Filename)
		if name == "upload" {
			name = "input.txt"
		}
		if err := os.WriteFile(filepath.Join(src, name), []byte(in.Text), 0o640); err != nil {
			return out, err
		}
		out.Path, out.Text = src, in.Text
	case engines.InputScope:
		if err := os.MkdirAll(workDir, 0o750); err != nil {
			return out, err
		}
		path := filepath.Join(workDir, "scope.yaml")
		if err := os.WriteFile(path, []byte(in.Text), 0o640); err != nil {
			return out, err
		}
		out.Path = path
	case engines.InputQuestion:
		out.Text = in.Text
	case engines.InputPR:
		out.Forge, out.Repo, out.Number = in.Forge, in.Repo, in.Number
	case engines.InputNetworks:
		out.Networks = in.Networks
	case engines.InputNone:
	default:
		return out, fmt.Errorf("unknown input kind %q", in.Kind)
	}
	return out, nil
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SafeName reduces a client file name to a plain base name.
func SafeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = unsafeChars.ReplaceAllString(name, "_")
	name = strings.TrimLeft(name, ".")
	if len(name) > 120 {
		name = name[len(name)-120:]
	}
	if name == "" || name == "_" {
		return "upload"
	}
	return name
}

// ResolveRepoPath maps a relative path to an absolute path under root, after
// following symlinks, and refuses anything that ends up outside root.
func ResolveRepoPath(root, rel string) (string, error) {
	if root == "" {
		return "", errors.New("local paths are switched off (set TERP_REPOS_DIR)")
	}
	if filepath.IsAbs(rel) || strings.Contains(rel, "\x00") {
		return "", errors.New("give a path relative to the repos folder")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("repos folder: %w", err)
	}
	p, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.Clean("/"+rel)))
	if err != nil {
		return "", fmt.Errorf("path %q not found under the repos folder", rel)
	}
	if p != realRoot && !strings.HasPrefix(p, realRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("path %q is outside the repos folder", rel)
	}
	return p, nil
}

// ValidateGitURL accepts https URLs without credentials.
func ValidateGitURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("only https:// git URLs are supported")
	}
	if u.User != nil {
		return errors.New("don't put credentials in the URL")
	}
	if strings.HasPrefix(u.Path, "-") || strings.ContainsAny(raw, " \t\n") {
		return errors.New("invalid git URL")
	}
	return nil
}

var refRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

// ValidateRef accepts a branch or tag name.
func ValidateRef(ref string) error {
	if ref == "" || (refRe.MatchString(ref) && !strings.Contains(ref, "..")) {
		return nil
	}
	return errors.New("invalid branch or tag name")
}

func (p *Preparer) clone(ctx context.Context, raw, ref, dst string, log io.Writer) error {
	if err := ValidateGitURL(raw); err != nil {
		return err
	}
	if err := ValidateRef(ref); err != nil {
		return err
	}
	git := p.Git
	if git == "" {
		git = "git"
	}
	args := []string{"clone", "--depth", "1", "--single-branch", "--no-tags"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, "--", raw, dst)
	cmd := exec.CommandContext(ctx, git, args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
	cmd.Stdout, cmd.Stderr = log, log
	fmt.Fprintf(log, "terp: git clone %s\n", raw)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone failed: %w", err)
	}
	return nil
}

// unpack extracts an archive into dst, or copies a single file there. It returns the
// folder to scan: dst, or its only subfolder when the archive wraps everything in one.
func (p *Preparer) unpack(file, dst string) (string, error) {
	lim := p.Limits
	if lim.MaxFiles == 0 {
		lim = DefaultLimits
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return "", err
	}
	lower := strings.ToLower(file)
	var err error
	switch {
	case strings.HasSuffix(lower, ".zip"):
		err = unzip(file, dst, lim)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		err = untar(file, dst, lim, true)
	case strings.HasSuffix(lower, ".tar"):
		err = untar(file, dst, lim, false)
	default:
		err = copyFile(file, filepath.Join(dst, filepath.Base(file)))
	}
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		return "", err
	}
	if len(entries) == 1 && entries[0].IsDir() {
		return filepath.Join(dst, entries[0].Name()), nil
	}
	return dst, nil
}

// target returns where an archive member goes, or an error if it would escape dst.
func target(dst, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
		return "", fmt.Errorf("archive entry %q has an absolute path", name)
	}
	p := filepath.Join(dst, filepath.FromSlash(name))
	if p != dst && !strings.HasPrefix(p, dst+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive entry %q points outside the folder", name)
	}
	return p, nil
}

func unzip(file, dst string, lim Limits) error {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return fmt.Errorf("not a valid zip file: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > lim.MaxFiles {
		return fmt.Errorf("the archive has more than %d files", lim.MaxFiles)
	}
	var total int64
	for _, f := range zr.File {
		p, err := target(dst, f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(p, 0o750); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			continue // symlinks, devices: skipped on purpose
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		n, err := writeLimited(p, rc, lim.MaxBytes-total)
		rc.Close()
		if err != nil {
			return err
		}
		total += n
	}
	return nil
}

func untar(file, dst string, lim Limits, gz bool) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	if gz {
		zr, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("not a valid .tar.gz file: %w", err)
		}
		defer zr.Close()
		r = zr
	}
	tr := tar.NewReader(r)
	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("not a valid tar file: %w", err)
		}
		p, err := target(dst, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			files++
			if files > lim.MaxFiles {
				return fmt.Errorf("the archive has more than %d files", lim.MaxFiles)
			}
			n, err := writeLimited(p, tr, lim.MaxBytes-total)
			if err != nil {
				return err
			}
			total += n
		}
	}
}

// ErrTooBig is returned when unpacked content passes MaxBytes.
var ErrTooBig = errors.New("the unpacked archive is too big")

func writeLimited(path string, r io.Reader, left int64) (int64, error) {
	if left <= 0 {
		return 0, ErrTooBig
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return 0, err
	}
	w, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(w, io.LimitReader(r, left+1))
	cerr := w.Close()
	if err != nil {
		return n, err
	}
	if n > left {
		return n, ErrTooBig
	}
	return n, cerr
}

func copyFile(src, dst string) error {
	r, err := os.Open(src)
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = writeLimited(dst, r, DefaultLimits.MaxBytes)
	return err
}

// ParseNetworks validates CIDRs. IPv4 networks may not be larger than a /16 and IPv6
// not larger than a /112, so a typo can't start a scan of half the internet.
func ParseNetworks(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, errors.New("give at least one network, e.g. 192.168.1.0/24")
	}
	if len(in) > 16 {
		return nil, errors.New("at most 16 networks per job")
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return nil, fmt.Errorf("%q is not a network in CIDR form", s)
		}
		ones, bits := n.Mask.Size()
		if (bits == 32 && ones < 16) || (bits == 128 && ones < 112) {
			return nil, fmt.Errorf("%s is too large to scan", s)
		}
		out = append(out, n.String())
	}
	return out, nil
}

var repoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)+$`)

// ValidatePR checks the fields of a PR/MR input.
func ValidatePR(forge, repo string, number int) error {
	if forge != "github" && forge != "gitlab" {
		return errors.New("forge must be github or gitlab")
	}
	if !repoRe.MatchString(repo) || strings.Contains(repo, "..") || len(repo) > 200 {
		return errors.New("repo must look like owner/name or group/subgroup/project")
	}
	if number < 1 {
		return errors.New("give the PR or MR number")
	}
	return nil
}
