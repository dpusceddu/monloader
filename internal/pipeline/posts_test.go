package pipeline

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/monbooru/monloader/internal/config"
	"github.com/monbooru/monloader/internal/gdl"
	"github.com/monbooru/monloader/internal/queue"
)

func TestMultiImagePosts(t *testing.T) {
	page := func(id string, num int) gdl.Item {
		return gdl.Item{Category: "pixiv", ID: id, Num: num, Meta: map[string]any{"category": "pixiv", "id": id, "num": strconv.Itoa(num), "count": "2"}}
	}
	pair := []gdl.Item{page("11", 0), page("11", 1)}
	for _, tc := range []struct {
		name, global, site string
		items              []gdl.Item
		ext                map[int]string
		want               []string
	}{
		{"default", "", "", pair, nil, []string{".jpg", ".jpg"}},
		{"retry", "cbz", "", pair, nil, []string{".cbz"}},
		{"override", "cbz", "separate", pair, nil, []string{".jpg", ".jpg"}},
		{"mixed", "cbz", "", pair, map[int]string{1: ".mp4"}, []string{".jpg", ".mp4"}},
		{"listing", "", "cbz", []gdl.Item{pair[0], pair[1], page("12", 0), page("13", 1), page("13", 2)}, nil, []string{".cbz", ".jpg", ".cbz"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.Downloader.MultiImage = tc.global
			cfg.Sites = []config.Site{{Name: "pixiv", MultiImage: tc.site}}
			fake := &fakeRunner{resolved: tc.items, extByIdx: tc.ext}
			for i := range tc.items {
				fake.writeIdx = append(fake.writeIdx, i)
			}
			var got []string
			q := lookupEnvCfg(t, fake, func(w http.ResponseWriter, r *http.Request) {
				f, h, err := r.FormFile("file")
				if err != nil {
					t.Error(err)
					return
				}
				defer f.Close()
				ext := filepath.Ext(h.Filename)
				got = append(got, ext)
				if ext == ".cbz" {
					data, _ := io.ReadAll(f)
					z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
					if err != nil || len(z.File) != 2 {
						t.Errorf("expected two pages, err=%v", err)
					}
				}
				reply(w, http.StatusCreated, map[string]any{"id": 9})
			}, cfg, nil, nil)
			job := waitJob(t, q, q.Enqueue("https://example.org/post", queue.Options{}))
			if !slices.Equal(got, tc.want) || job.Summary.Created != len(tc.want) {
				t.Errorf("got %v, want %v (%+v)", got, tc.want, job.Summary)
			}
			if tc.name == "retry" && fake.gotArchive != gdl.ArchiveBypass {
				t.Error("previously imported pages would be skipped")
			}
		})
	}
}
