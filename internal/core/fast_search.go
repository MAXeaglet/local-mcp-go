package core

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var defaultExcludedDirs = map[string]struct{}{
	"node_modules": {}, ".git": {}, ".hg": {}, ".svn": {},
	"dist": {}, "build": {}, "out": {}, "target": {},
	".next": {}, ".nuxt": {}, ".cache": {}, ".parcel-cache": {},
	"__pycache__": {}, ".venv": {}, "venv": {}, ".tox": {},
	"vendor": {}, ".worktrees": {}, "worktrees": {},
	"$recycle.bin": {}, "system volume information": {},
}

// SearchOptions configures indexed file search.
type SearchOptions struct {
	RootDir        string
	Query          string
	Pattern        string
	IsRegex        bool
	CaseSensitive  bool
	FileType       string // "file", "dir", "any"
	Extensions     []string
	IncludeHidden  bool
	FilterDirs     bool
	ExcludeDirs    []string
	MaxDepth       int
	MaxResults     int
	Offset         int
	SortBy         string // "relevance", "mtime", "ctime", "size", "name"
	SortOrder      string // "asc", "desc"
	ModifiedAfter  time.Time
	ModifiedBefore time.Time
}

// SearchHit represents one matched file or directory.
type SearchHit struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	Mtime string `json:"mtime"`
	Score int    `json:"-"`
	modTs int64
}

// SearchResult is the paginated response of SearchFiles.
type SearchResult struct {
	Root       string      `json:"root"`
	Engine     string      `json:"engine"`
	Count      int         `json:"count"`
	Total      int         `json:"total"`
	Offset     int         `json:"offset"`
	Truncated  bool        `json:"truncated"`
	DurationMs int64       `json:"durationMs"`
	Entries    []SearchHit `json:"entries"`
}

// SearchFiles executes a fast file search using Everything/Spotlight when possible, falling back to Go walk.
func SearchFiles(ctx context.Context, opts SearchOptions) SearchResult {
	started := time.Now()
	if opts.MaxResults <= 0 || opts.MaxResults > 500 {
		opts.MaxResults = 100
	}
	if opts.FileType == "" {
		opts.FileType = "any"
	}
	needle := opts.Query
	if needle == "" {
		needle = opts.Pattern
	}

	var re *regexp.Regexp
	if opts.IsRegex && needle != "" {
		pat := needle
		if !opts.CaseSensitive {
			pat = "(?i)" + pat
		}
		re, _ = regexp.Compile(pat)
	}

	extSet := make(map[string]struct{}, len(opts.Extensions))
	for _, e := range opts.Extensions {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if e != "" {
			extSet["."+e] = struct{}{}
		}
	}
	excludeSet := make(map[string]struct{})
	if opts.FilterDirs {
		for k := range defaultExcludedDirs {
			excludeSet[k] = struct{}{}
		}
	}
	for _, d := range opts.ExcludeDirs {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" {
			excludeSet[d] = struct{}{}
		}
	}

	matchName := func(name, relPath string) (bool, int) {
		if needle == "" {
			return true, 1
		}
		if re != nil {
			if re.MatchString(name) {
				return true, 10
			}
			if re.MatchString(relPath) {
				return true, 5
			}
			return false, 0
		}
		n, r, q := name, relPath, needle
		if !opts.CaseSensitive {
			n = strings.ToLower(n)
			r = strings.ToLower(r)
			q = strings.ToLower(q)
		}
		if n == q {
			return true, 100
		}
		if strings.HasPrefix(n, q) {
			return true, 50
		}
		if strings.Contains(n, q) {
			return true, 20
		}
		if strings.Contains(r, q) {
			return true, 10
		}
		if ok, _ := filepath.Match(q, n); ok {
			return true, 15
		}
		return false, 0
	}

	hits := make([]SearchHit, 0, 64)
	engine := "go-walk"

	// Try native Everything / Spotlight first for simple non-regex queries
	if !opts.IsRegex && needle != "" && opts.MaxDepth == 0 {
		if nativePaths, ok := QueryEverything(ctx, opts.RootDir, needle, opts.MaxResults*4); ok && len(nativePaths) > 0 {
			engine = "native-index"
			for _, p := range nativePaths {
				if !IsPathInside(opts.RootDir, p) {
					continue
				}
				rel, rerr := filepath.Rel(opts.RootDir, p)
				if rerr != nil || rel == "." {
					continue
				}
				st, err := os.Stat(p)
				if err != nil {
					continue
				}
				isDir := st.IsDir()
				skipSeg := false
				segs := strings.Split(rel, string(filepath.Separator))
				for i, seg := range segs {
					if seg == "" || seg == "." {
						continue
					}
					if IsPrivateRuntimeSegment(seg) || (!opts.IncludeHidden && strings.HasPrefix(seg, ".")) {
						skipSeg = true
						break
					}
					if i < len(segs)-1 || isDir {
						if _, ex := excludeSet[strings.ToLower(seg)]; ex {
							skipSeg = true
							break
						}
					}
				}
				if skipSeg {
					continue
				}
				if opts.FileType == "file" && isDir {
					continue
				}
				if opts.FileType == "dir" && !isDir {
					continue
				}
				if len(extSet) > 0 && !isDir {
					if _, ok := extSet[strings.ToLower(filepath.Ext(p))]; !ok {
						continue
					}
				}
				if !opts.ModifiedAfter.IsZero() && st.ModTime().Before(opts.ModifiedAfter) {
					continue
				}
				if !opts.ModifiedBefore.IsZero() && st.ModTime().After(opts.ModifiedBefore) {
					continue
				}
				matched, score := matchName(st.Name(), rel)
				if !matched {
					continue
				}
				typ := "file"
				if isDir {
					typ = "dir"
				}
				hits = append(hits, SearchHit{
					Name:  st.Name(),
					Path:  p,
					Type:  typ,
					Size:  st.Size(),
					Mtime: st.ModTime().UTC().Format(time.RFC3339),
					Score: score,
					modTs: st.ModTime().UnixNano(),
				})
			}
		}
	}

	if len(hits) == 0 {
		engine = "go-walk"
		rootClean := filepath.Clean(opts.RootDir)
		rootDepth := strings.Count(rootClean, string(filepath.Separator))
		_ = filepath.WalkDir(rootClean, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ctx.Err() != nil {
				return filepath.SkipAll
			}
			if p == rootClean {
				return nil
			}
			name := d.Name()
			if IsPrivateRuntimeSegment(name) || (!opts.IncludeHidden && strings.HasPrefix(name, ".")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if _, skip := excludeSet[strings.ToLower(name)]; skip {
					return filepath.SkipDir
				}
				if opts.MaxDepth > 0 {
					depth := strings.Count(filepath.Clean(p), string(filepath.Separator)) - rootDepth
					if depth > opts.MaxDepth {
						return filepath.SkipDir
					}
				}
			}
			if opts.FileType == "file" && d.IsDir() {
				return nil
			}
			if opts.FileType == "dir" && !d.IsDir() {
				return nil
			}
			if len(extSet) > 0 && !d.IsDir() {
				if _, ok := extSet[strings.ToLower(filepath.Ext(name))]; !ok {
					return nil
				}
			}
			rel, _ := filepath.Rel(rootClean, p)
			matched, score := matchName(name, rel)
			if !matched {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			if !opts.ModifiedAfter.IsZero() && info.ModTime().Before(opts.ModifiedAfter) {
				return nil
			}
			if !opts.ModifiedBefore.IsZero() && info.ModTime().After(opts.ModifiedBefore) {
				return nil
			}
			typ := "file"
			if d.IsDir() {
				typ = "dir"
			}
			hits = append(hits, SearchHit{
				Name:  name,
				Path:  p,
				Type:  typ,
				Size:  info.Size(),
				Mtime: info.ModTime().UTC().Format(time.RFC3339),
				Score: score,
				modTs: info.ModTime().UnixNano(),
			})
			if len(hits) >= 2000 {
				return filepath.SkipAll
			}
			return nil
		})
	}

	desc := strings.ToLower(opts.SortOrder) == "desc"
	switch strings.ToLower(opts.SortBy) {
	case "mtime", "ctime":
		sort.Slice(hits, func(i, j int) bool {
			if desc {
				return hits[i].modTs > hits[j].modTs
			}
			return hits[i].modTs < hits[j].modTs
		})
	case "size":
		sort.Slice(hits, func(i, j int) bool {
			if desc {
				return hits[i].Size > hits[j].Size
			}
			return hits[i].Size < hits[j].Size
		})
	case "name":
		sort.Slice(hits, func(i, j int) bool {
			if desc {
				return strings.ToLower(hits[i].Name) > strings.ToLower(hits[j].Name)
			}
			return strings.ToLower(hits[i].Name) < strings.ToLower(hits[j].Name)
		})
	default: // relevance
		sort.Slice(hits, func(i, j int) bool {
			if hits[i].Score != hits[j].Score {
				return hits[i].Score > hits[j].Score
			}
			return hits[i].modTs > hits[j].modTs
		})
	}

	total := len(hits)
	start := opts.Offset
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	end := start + opts.MaxResults
	if end > total {
		end = total
	}
	page := hits[start:end]
	return SearchResult{
		Root:       opts.RootDir,
		Engine:     engine,
		Count:      len(page),
		Total:      total,
		Offset:     start,
		Truncated:  end < total,
		DurationMs: time.Since(started).Milliseconds(),
		Entries:    page,
	}
}
