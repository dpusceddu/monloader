package pipeline

import (
	"path/filepath"
	"strings"

	"github.com/monbooru/monloader/internal/gdl"
	"github.com/monbooru/monloader/internal/kwdict"
	"github.com/monbooru/monloader/internal/mapping"
	"github.com/monbooru/monloader/internal/queue"
)

// Resolve and download both use page offsets. Collapse queue rows only after
// matching the two passes, leaving archive skips and continuation offsets alone.
func (p *Processor) postBundles(job *queue.Job, items []gdl.Item, entries []*gdl.Downloaded, blocked map[int]string) map[int][]gdl.Downloaded {
	var bundles map[int][]gdl.Downloaded
	var snap *queue.Job
	cfg := p.cfg.Current()
	for start, end := 0, 0; start < len(items); start = end {
		first := items[start]
		end = start + 1
		for end < len(items) && items[end].Category == first.Category && items[end].ID == first.ID {
			end++
		}
		if !numberedPost(items[start:end]) || !cfg.BundlePosts(first.Category) {
			continue
		}
		if snap == nil {
			snap = job.Snapshot()
		}
		// An uncounted post at the edge of a search window may be incomplete.
		if kwdict.Int(first.Meta, "count") == 0 && ((start == 0 && snap.Offset != 0) || (end == len(items) && snap.Capped)) {
			continue
		}
		var pages []gdl.Downloaded
		for i := start; i < end; i++ {
			d := entries[i]
			if _, out := blocked[i]; out || d == nil || !written(*d) || !pageImage(d.Path) {
				break
			}
			if kwdict.String(d.Meta, "category") != first.Category || postKeyOf(d.Meta) != (postKey{first.ID, items[i].Num}) {
				break
			}
			if _, hit := p.mapper.Blacklisted(d.Meta); hit || p.flattenedErr(d.Meta) != nil {
				break
			}
			pages = append(pages, *d)
		}
		if len(pages) == end-start {
			if bundles == nil {
				bundles = make(map[int][]gdl.Downloaded)
			}
			bundles[start] = pages
		}
	}
	if len(bundles) > 0 {
		rows := snap.Items
		kept := rows[:0]
		for i := 0; i < len(rows); i += max(1, len(bundles[i])) {
			kept = append(kept, rows[i])
		}
		job.SetItems(kept)
	}
	return bundles
}

func numberedPost(items []gdl.Item) bool {
	if len(items) < 2 {
		return false
	}
	first := items[0]
	if first.ID == "" || first.Category == "" || first.Category == mapping.CategoryDirectlink || first.Subcategory == "pool" ||
		first.Num < 0 || first.Num > 1 {
		return false
	}
	for i, it := range items {
		if it.ID != first.ID || it.Category != first.Category || it.Num != first.Num+i {
			return false
		}
		if n := kwdict.Int(it.Meta, "count"); n > 0 && n != len(items) {
			return false
		}
	}
	return true
}

func pageImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".jxl":
		return true
	}
	return false
}
