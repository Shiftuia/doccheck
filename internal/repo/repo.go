// Package repo reads the tracked files of a git repository: the files of the
// index that exist on disk, their content (cached), the tracked directories
// and name indices rules use to resolve a path, and files at another ref.
package repo

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Repo is the tracked files of one git repository rooted at Root, as the
// rules see them: the git index filtered to files that still exist on disk.
type Repo struct {
	Root  string
	Files []string // slash-separated, relative to Root, sorted

	tracked  map[string]bool
	dirs     map[string]bool
	top      map[string]bool
	basename map[string]bool
	suffixes map[string]bool
	cache    map[string]string
}

// ListFiles runs `git -C root ls-files -z` and returns the tracked files that
// still exist on disk (a file deleted in the work tree but still in the index
// is not part of the tree being checked).
func ListFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git ls-files: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("git ls-files: %v", err)
	}
	var files []string
	for _, b := range bytes.Split(out, []byte{0}) {
		name := string(b)
		if name == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			continue
		}
		files = append(files, name)
	}
	return files, nil
}

// New builds a Repo from root and its tracked, existing files.
func New(root string, files []string) *Repo {
	r := &Repo{
		Root:     root,
		Files:    append([]string(nil), files...),
		tracked:  map[string]bool{},
		dirs:     map[string]bool{},
		top:      map[string]bool{},
		basename: map[string]bool{},
		suffixes: map[string]bool{},
		cache:    map[string]string{},
	}
	sort.Strings(r.Files)
	for _, f := range r.Files {
		r.tracked[f] = true
		r.top[strings.SplitN(f, "/", 2)[0]] = true
		r.basename[path.Base(f)] = true
		for d := path.Dir(f); d != "."; d = path.Dir(d) {
			r.dirs[d] = true
		}
	}
	all := append(append([]string(nil), r.Files...), sortedKeys(r.dirs)...)
	for _, p := range all {
		for i := range p {
			if p[i] == '/' {
				r.suffixes[p[i+1:]] = true
			}
		}
	}
	return r
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Tracked reports whether p is a tracked file.
func (r *Repo) Tracked(p string) bool { return r.tracked[p] }

// Dir reports whether p is a directory holding a tracked file.
func (r *Repo) Dir(p string) bool { return r.dirs[p] }

// Exists reports whether p is a tracked file or a directory holding one.
func (r *Repo) Exists(p string) bool { return r.tracked[p] || r.dirs[p] }

// Top reports whether name is a top-level tracked path segment.
func (r *Repo) Top(name string) bool { return r.top[name] }

// Basename reports whether name is the base name of some tracked file.
func (r *Repo) Basename(name string) bool { return r.basename[name] }

// Suffix reports whether p is the tail (after some "/") of some tracked file
// or directory path.
func (r *Repo) Suffix(p string) bool { return r.suffixes[p] }

// Resolves reports whether a relative path names a tracked file or directory
// the way a repo path or an import path is read: from the repository root,
// from the citing document's directory, or as the tail of a deeper tracked
// path (a doc may name "static/x.js" for "ui/static/x.js").
func (r *Repo) Resolves(p, from string) bool {
	return r.Exists(p) || r.Exists(path.Join(path.Dir(from), p)) || r.Suffix(p)
}

// Read returns the content of a tracked file, cached after the first read.
func (r *Repo) Read(name string) (string, error) {
	if s, ok := r.cache[name]; ok {
		return s, nil
	}
	b, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	r.cache[name] = string(b)
	return string(b), nil
}

// MustRead returns the content of a tracked file, or "" if it cannot be
// read (the file is tracked and was selected from the existing index, so
// this should not happen outside a race).
func (r *Repo) MustRead(name string) string {
	s, _ := r.Read(name)
	return s
}

// LstatExists reports whether p exists in the work tree (file, directory or
// symlink), tracked or not.
func LstatExists(root, p string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
	return err == nil
}

// Show returns the content of path at ref via `git show <ref>:<path>`.
func Show(root, ref, path string) (string, error) {
	cmd := exec.Command("git", "-C", root, "show", ref+":"+path)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git show %s:%s: %s", ref, path, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git show %s:%s: %v", ref, path, err)
	}
	return string(out), nil
}

// ResolveRef reports whether ref names a commit the repository at root can
// resolve.
func ResolveRef(root, ref string) error {
	cmd := exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: cannot resolve ref", ref)
	}
	return nil
}
