package vault

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGalleryDatesAndUpgrade(t *testing.T) {
	v, _ := makeVault(t)
	src := t.TempDir()
	ctx := context.Background()
	for name, date := range map[string]string{"z.png": "2020:03:01", "a.png": "2020:02:29", "b.png": "2019:01:02", "n.png": "0000:00:00", "duplicate.png": "2019:01:02"} {
		if err := os.WriteFile(filepath.Join(src, name), galleryImage("png", date, 1), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := v.Import(ctx, src); err != nil || r.Verified != 4 || r.Duplicates != 1 {
		t.Fatal(r, err)
	}
	root := v.root
	if err := v.db.exec("DROP TABLE photo_info"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	other, err := Unlock(root, testPass)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Lock()
	for _, c := range []struct {
		q     PhotoFilter
		names string
	}{
		{PhotoFilter{IncludeUndated: true}, "z.png,a.png,b.png,n.png"},
		{PhotoFilter{From: "2020-02-29", To: "2020-03-01"}, "z.png,a.png"},
		{PhotoFilter{From: "2020-02-29", To: "2020-02-29"}, "a.png"},
		{PhotoFilter{From: "2020-03-01", IncludeUndated: true}, "z.png,n.png"},
		{PhotoFilter{To: "2019-01-02"}, "b.png"},
		{PhotoFilter{UndatedOnly: true}, "n.png"},
		{PhotoFilter{From: "2040-01-01"}, ""},
	} {
		page, err := other.ListPhotos(ctx, c.q, "")
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, p := range page.Items {
			names = append(names, p.Name)
		}
		if strings.Join(names, ",") != c.names || page.Total != len(names) {
			t.Fatal(page, c)
		}
	}
	for _, q := range []PhotoFilter{{From: "2021-02-29"}, {From: "2022-01-02", To: "2022-01-01"}, {To: "not a date"}} {
		if _, err = other.ListPhotos(ctx, q, ""); err != ErrFilter {
			t.Fatal(err)
		}
	}
	other.Lock()
	if _, err = other.ListPhotos(ctx, PhotoFilter{}, ""); err != ErrLocked {
		t.Fatal(err)
	}
}

func TestGalleryCursor(t *testing.T) {
	v, _ := makeVault(t)
	ctx := context.Background()
	for i := range 26 {
		id := fmt.Sprintf("%032x", i)
		if err := v.db.exec("INSERT INTO objects VALUES(?,?,'1','jpeg')", id, id+id); err != nil {
			t.Fatal(err)
		}
		day := "2022-01-01"
		if i == 25 {
			day = ""
		}
		if err := v.db.saveMetadata(id, "same.jpg", metadata{day, 1}); err != nil {
			t.Fatal(err)
		}
	}
	q := PhotoFilter{IncludeUndated: true}
	a, err := v.ListPhotos(ctx, q, "")
	if err != nil || len(a.Items) != 24 || a.Next != fmt.Sprintf("%032x", 23) {
		t.Fatal(a, err)
	}
	b, err := v.ListPhotos(ctx, q, a.Next)
	if err != nil || len(b.Items) != 2 || b.Items[0].ID != fmt.Sprintf("%032x", 24) || b.Next != "" {
		t.Fatal(b, err)
	}
	if _, err = v.ListPhotos(ctx, PhotoFilter{UndatedOnly: true}, a.Next); err != ErrPhoto {
		t.Fatal("cursor outside filter")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = v.ListPhotos(cancelled, q, ""); !errors.Is(err, context.Canceled) {
		t.Fatal("late query")
	}
}
