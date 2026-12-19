package work

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/wahhheee/aint/internal/store"
)

// 利用同一份有设定、模板和图片的作品填充书架。三种封面引用应解析到同一张图片。
func filledShelf(t testing.TB, count int) (*Service, string) {
	t.Helper()
	s, _ := newTestImporter(t)
	set, err := FromFS(os.DirFS("../../testdata/works/misty-harbor"), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _ := set.Get("work.yaml")
	assets, _ := set.Get("assets.yaml")
	cover, _ := set.Get("assets/cover.webp")
	for i := range count {
		data := bytes.Replace(manifest, []byte("aint.misty-harbor"), fmt.Appendf(nil, "shelf.book-%d", i), 1)
		set.files["assets.yaml"] = assets
		switch i % 3 {
		case 1:
			data = bytes.Replace(data, []byte("assets/cover.webp"), []byte("cover"), 1)
		case 2:
			data = bytes.Replace(data, []byte("assets/cover.webp"), []byte("harbor-front"), 1)
			set.files["assets.yaml"] = append(bytes.Clone(assets), []byte("\n- path: assets/cover.webp\n  id: harbor-front\n")...)
		}
		set.files["work.yaml"] = data
		imp, err := s.ImportFileSet(t.Context(), set, Source{Type: "zip"})
		if err != nil {
			t.Fatal(err)
		}
		if !imp.Created {
			t.Fatalf("无法填充书架 %+v", imp.Report)
		}
	}
	s.Trim()
	return s, AssetURL(Asset{Blob: store.HashBytes(cover)})
}

func TestShelfFollowsMutableCover(t *testing.T) {
	ctx := t.Context()
	s, _ := newTestImporter(t)
	set := NewFileSet()
	set.files["work.yaml"] = []byte(minimalManifest + "cover: front\n")
	set.files["assets.yaml"] = []byte("- path: assets/jacket.webp\n  id: front\n")
	set.files["README.md"] = []byte("# 作品简介")
	src := Source{Type: "dev", Path: t.TempDir()}
	var version string
	for _, name := range []string{"cover.webp", "bg/fog.webp"} {
		cover, err := os.ReadFile("../../testdata/works/misty-harbor/assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		set.files["assets/jacket.webp"] = cover
		imp, err := s.ImportFileSet(ctx, set, src)
		if err != nil {
			t.Fatal(err)
		}
		if version != "" && version != imp.VersionID {
			t.Fatal("开发版本被替换")
		}
		version = imp.VersionID
		s.cache.Clear()
		expected := AssetURL(Asset{Blob: store.HashBytes(cover)})
		list, err := s.List(ctx)
		if err != nil || len(list) != 1 || list[0].CoverURL != expected {
			t.Fatalf("书架封面未更新 %v %v", list, err)
		}
		detail, err := s.Get(ctx, imp.WorkID)
		if err != nil || detail.CoverURL != expected || detail.ReadmeHTML == "" || s.cache.Len() != 0 {
			t.Fatalf("查看详情应按同一份快照读取封面和简介，且不加载完整作品 %v", err)
		}
	}
}

func BenchmarkShelf(b *testing.B) {
	benchmarkShelf(b, false)
}

func BenchmarkShelfCold(b *testing.B) {
	benchmarkShelf(b, true)
}

func benchmarkShelf(b *testing.B, cold bool) {
	s, expected := filledShelf(b, 48)
	b.ReportAllocs()
	for b.Loop() {
		if cold {
			s.Trim()
		}
		list, err := s.List(b.Context())
		if err != nil || len(list) != 48 {
			b.Fatalf("书架不完整 %d %v", len(list), err)
		}
		for _, w := range list {
			if w.CoverURL != expected {
				b.Fatalf("%s 的封面缺失", w.ID)
			}
		}
	}
}
