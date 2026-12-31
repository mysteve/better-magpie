package provider

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/appdir"
)

// Keep the wire format separate from Provider. Headers, extra keys and
// per-account credentials must never be serialized into a preview.
type MagpieItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Preset      string `json:"preset"`
	BaseURL     string `json:"baseUrl"`
	Status      string `json:"status"`
	KeyMasked   string `json:"keyMasked"`
	ModelsCount int    `json:"modelsCount"`
	Reason      string `json:"reason"`
}

type MagpiePreview struct {
	Found      bool         `json:"found"`
	SourceDir  string       `json:"sourceDir"`
	Total      int          `json:"total"`
	Importable int          `json:"importable"`
	Duplicate  int          `json:"duplicate"`
	Items      []MagpieItem `json:"items"`
}

type MagpieResult struct {
	Imported  int      `json:"imported"`
	Skipped   int      `json:"skipped"`
	SourceDir string   `json:"sourceDir"`
	Names     []string `json:"names"`
}

func magpieDirs(dir string) []string {
	if dir != "" {
		return []string{dir}
	}
	var dirs []string
	if x := appdir.Getenv("XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, filepath.Join(x, "magpie"))
	}
	if home, err := appdir.Home(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "magpie"))
	}
	if local := appdir.Getenv("LOCALAPPDATA"); local != "" {
		dirs = append(dirs, filepath.Join(local, "Programs", "magpie", "data"))
	}
	return dirs
}

// The source never goes through a settings loader, migration or recovery
// routine. Even a broken file must stay exactly as Magpie left it.
func magpieSource(dir string) (file, string, error) {
	for _, root := range magpieDirs(dir) {
		path := filepath.Join(root, "providers.json")
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return file{}, "", ErrUnreadable
		}
		if own, err := os.Stat(Path()); err == nil && os.SameFile(own, info) {
			return file{}, "", nil
		}
		// A custom source can also be an ancestor of the destination.
		// Compare directory identities to catch junctions and aliases.
		src, err := os.Stat(root)
		if err != nil {
			return file{}, "", ErrUnreadable
		}
		for d := appdir.Config(); ; d = filepath.Dir(d) {
			if dst, err := os.Stat(d); err == nil && os.SameFile(src, dst) {
				return file{}, "", nil
			}
			if filepath.Dir(d) == d {
				break
			}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return file{}, "", ErrUnreadable
		}
		f, err := parseProviders(b)
		if err != nil {
			return file{}, "", ErrUnreadable
		}
		return f, filepath.Clean(root), nil
	}
	return file{}, "", nil
}

// Local usage history and edit timestamps aren't part of the configuration.
// Ignore the assigned ID so a previous collision is recognized on reimport.
func magpieConfig(p Provider) string {
	p.ID, p.Was, p.Gave, p.Edited = "", nil, nil, time.Time{}
	b, _ := json.Marshal(p)
	return string(b)
}

func magpieItem(p Provider, id, status string) MagpieItem {
	base := firstURL(p)
	if base == "" {
		base = p.Decide
		if p.IsVertex() && p.Vertex != nil {
			base = p.Vertex.BaseURL
		}
	}
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
		base = u.String()
	} else {
		base = ""
	}
	return MagpieItem{ID: magpieLabel(p, id), Name: magpieLabel(p, p.Name), Preset: magpieLabel(p, p.Preset),
		BaseURL: magpieLabel(p, base), Status: status, KeyMasked: Mask(p.Key), ModelsCount: len(p.Models)}
}

func magpieLabel(p Provider, s string) string {
	s = p.MaskError(s)
	for _, k := range p.Keys {
		p.Key = k.Key
		s = p.MaskError(s)
	}
	return s
}

func magpiePlan(dir string, ids []string) (MagpiePreview, file, error) {
	src, root, err := magpieSource(dir)
	out := MagpiePreview{Found: root != "", SourceDir: root, Items: []MagpieItem{}}
	if err != nil || !out.Found {
		return out, file{}, err
	}
	dst, err := read()
	if err != nil {
		return out, file{}, ErrUnreadable
	}
	taken := map[string]bool{"magpie": true, "group": true, autoID: true}
	seen := make(map[string]bool)
	for _, p := range dst.Providers {
		taken[p.ID] = true
		for _, old := range p.Was {
			taken[old] = true
		}
		seen[magpieConfig(normalize(p.clone()))] = true
	}
	for _, d := range dst.Deleted {
		taken[d.ID] = true
	}
	// Append in Magpie's display order without changing local priority.
	// Entries without endpoints are subscription picks, not sign-ins.
	for _, p := range ordered(src.Providers, src.Order) {
		if !hasEndpoint(p) {
			continue
		}
		id := p.ID
		if len(ids) != 0 && !slices.Contains(ids, magpieLabel(p, id)) {
			continue
		}
		p.Was, p.Gave = nil, nil
		p.ID = Slug(id)
		if p.ID == "" {
			p.ID = "provider"
		}
		status := "new"
		if taken[p.ID] || subscriptionID(p.ID) || id != p.ID {
			status = "conflict"
			base := p.ID + "-magpie"
			p.ID = base
			for n := 2; taken[p.ID] || subscriptionID(p.ID); n++ {
				p.ID = base + "-" + itoa(n)
			}
		}
		if p.Name == "" {
			p.Name = id
		}
		if err := prepareSave(&p, true); err != nil || !hasEndpoint(p) {
			// Validation errors can contain a URL or another secret.
			return out, file{}, errors.New("invalid Magpie provider configuration")
		}
		key := magpieConfig(p)
		if seen[key] {
			status = "duplicate"
			out.Duplicate++
		} else {
			seen[key], taken[p.ID] = true, true
			dst.Providers = append(dst.Providers, p)
			out.Importable++
		}
		out.Items = append(out.Items, magpieItem(p, id, status))
	}
	out.Total = len(out.Items)
	return out, dst, nil
}

func PreviewMagpie(dir string) (MagpiePreview, error) {
	out, _, err := magpiePlan(dir, nil)
	return out, err
}

var magpieImportMu sync.Mutex

func ImportMagpie(dir string, ids []string) (MagpieResult, error) {
	magpieImportMu.Lock()
	defer magpieImportMu.Unlock()
	plan, dst, err := magpiePlan(dir, ids)
	result := MagpieResult{SourceDir: plan.SourceDir, Skipped: plan.Duplicate, Names: []string{}}
	if err != nil || plan.Importable == 0 {
		return result, err
	}
	if err := store(dst); err != nil {
		return result, err
	}
	for _, item := range plan.Items {
		if item.Status != "duplicate" {
			result.Names = append(result.Names, item.Name)
		}
	}
	result.Imported = len(result.Names)
	return result, nil
}
