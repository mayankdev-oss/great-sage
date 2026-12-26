//go:build windows && gallerysmoke && production

package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	win "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

// Only linked by the opt-in Windows test binary. The WebView and encrypted
// vault use temporary test folders. No owner files or credentials are read.
type GalleryProbe struct{ result chan string }

func (p *GalleryProbe) Finish(status string) { p.result <- status }

func TestNativeGalleryBridge(t *testing.T) {
	// Go tests run on a worker thread. WebView2 requires a COM apartment
	// on the exact thread that owns the message loop.
	goruntime.LockOSThread()
	defer goruntime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != windows.Errno(1) {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	root, source := t.TempDir(), t.TempDir()
	f, err := os.Create(filepath.Join(source, "trial.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 832, 416))); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	code := vault.GenerateRecovery()
	v, err := vault.Create(root, "only a disposable test", code, code)
	if err != nil {
		t.Fatal(err)
	}
	r, err := v.Import(context.Background(), source)
	v.Lock()
	if err != nil || r.Verified != 1 {
		t.Fatal(r, err)
	}

	app := &App{folder: root}
	probe := &GalleryProbe{result: make(chan string, 1)}
	finished := make(chan string, 1)
	t.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--inprivate --disable-background-networking")
	err = wails.Run(&options.App{
		Title: "Family Vault test", Width: 1000, Height: 700, StartHidden: true,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{app, probe},
		Windows:   &win.Options{WebviewUserDataPath: t.TempDir()},
		OnStartup: app.startup,
		OnDomReady: func(ctx context.Context) {
			go func() {
				select {
				case result := <-probe.result:
					finished <- result
				case <-time.After(18 * time.Second):
					finished <- "native callback timed out"
				}
				runtime.Quit(ctx)
			}()
			runtime.WindowExecJS(ctx, bridgeCheck)
		},
		OnShutdown: func(context.Context) { app.lock(false) },
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-finished:
		if status != "ok" {
			t.Fatal(status)
		}
	default:
		t.Fatal("window exited before verification")
	}
}

const bridgeCheck = `
(async () => {
 let stage="startup";
 const api=window.go.main.App;
 try {
  stage="open";
  const view=await api.Open("unlock","only a disposable test","");
  if(!view.Session || view.Photos!=="1")throw Error();
  stage="undated filter";
  const page=await api.ListPhotos(view.Session,{From:"",To:"",UndatedOnly:true,IncludeUndated:false},"");
  if(page.Total!==1||page.Items[0].Name!=="trial.png")throw Error();
  const id=page.Items[0].ID;
  for(const full of [false,true]){
    stage=full?"full resolution":"preview";
    const image=await api.ReadPhoto(view.Session,id,full);
    const bytes=Uint8Array.from(atob(image.Data),ch=>ch.charCodeAt(0));
    const url=URL.createObjectURL(new Blob([bytes],{type:image.Mime}));
    const img=new Image();
    img.src=url;
    await img.decode();
    URL.revokeObjectURL(url);
    if(img.naturalWidth!==(full?832:480))throw Error();
  }
  stage="fullscreen API";
  if(typeof window.runtime.WindowFullscreen!=="function"||typeof window.runtime.WindowUnfullscreen!=="function")throw Error();
  stage="lock";
  await api.Lock();
  let rejected=false;
  try{await api.ReadPhoto(view.Session,id,false)}catch{rejected=true}
  if(!rejected)throw Error();
  stage="ok";
 }finally{
  await window.go.main.GalleryProbe.Finish(stage);
 }
})()`
