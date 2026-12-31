package gateway

import (
	"cmp"
	"github.com/yetone/magpie/internal/provider"
	"slices"
	"strings"
)

func mediaModels(video bool) (all []string, def string) {
	if video {
		def, _ = videomaker()
	} else {
		def = Drawer()
	}
	if def == "" {
		return nil, ""
	}
	all = []string{def}
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		ms := OfferedVideomakers(p)
		if !video {
			ms = OfferedDrawers(p)
		}
		for _, m := range ms {
			if ref := p.ID + "/" + m.ID; !slices.Contains(all, ref) {
				all = append(all, ref)
			}
		}
	}
	return all, def
}

// ImageModel is a model magpie draws with, as an agent's own list of
// image models names it (Pi's, internal/agent/pi_extension.go).
type ImageModel struct {
	ID     string // provider/model, what /v1/images takes as model
	Name   string // as the agent's list names its chat models (provider.LabelsFor)
	Images bool   // it takes images as input too
}

// ImageModelsFor are the models generate_image may be asked for
// (mediaModels), the Settings › Models › Images default first, each named
// as the agent of that id's list names a chat model (provider.LabelsFor):
// "GPT Image 2 · ChatGPT", the name the user gave it, or with Model IDs as
// names "codex/gpt-image-2" (#8645: omp's models.yml still said "GPT Image
// · ChatGPT" there). None when image generation is off.
func ImageModelsFor(agent string) []ImageModel {
	all, _ := mediaModels(false)
	if len(all) == 0 {
		return nil
	}
	names := provider.HeldSettings().ModelNames
	known := map[string]int{}
	var es []provider.Entry
	var takes []bool
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		// every drawer, so a default the user unticked is labelled too
		for _, m := range Drawers(p) {
			ref := p.ID + "/" + m.ID
			if _, ok := known[ref]; ok {
				continue
			}
			e := provider.Entry{ID: ref, Model: m.ID, Name: cmp.Or(m.Name, m.ID), Plain: m.Plain, By: m.By, Provider: &p}
			if n, ok := names[ref]; ok && n != "" {
				e.Name, e.Default = n, e.Name
			}
			known[ref] = len(es)
			es, takes = append(es, e), append(takes, m.Images)
		}
	}
	labels := provider.LabelsFor(agent, es)
	barred := barredFor(agent)
	out := make([]ImageModel, 0, len(all))
	for _, ref := range all {
		if pid, _, _ := strings.Cut(ref, "/"); slices.Contains(barred, pid) {
			continue // the agent may not draw on it (OnlyAgents)
		}
		m := ImageModel{ID: ref, Name: ref}
		if i, ok := known[ref]; ok {
			m.Name, m.Images = labels[i], takes[i]
		}
		out = append(out, m)
	}
	return out
}

// mediaModelsFor is mediaModels less those r's gateway key may not use.
