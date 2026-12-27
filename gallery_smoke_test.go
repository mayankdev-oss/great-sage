//go:build windows && gallerysmoke && production

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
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
	models := os.Getenv("FV_FACE_TEST") == "1"
	samples := models && os.Getenv("FV_OPENCV_TEST") == "1"
	count := 1
	if samples {
		raw, err := exec.Command("python", "scripts/opencv-reference.py").Output()
		if err != nil {
			t.Fatal(err)
		}
		defer clear(raw)
		var fixtures []struct {
			Name string
			PNG  []byte
		}
		if json.Unmarshal(raw, &fixtures) != nil || len(fixtures) != 3 {
			t.Fatal("test fixtures")
		}
		for _, img := range fixtures {
			if err := os.WriteFile(filepath.Join(source, img.Name+".png"), img.PNG, 0600); err != nil {
				t.Fatal(err)
			}
			count++
		}
	}
	code := vault.GenerateRecovery()
	v, err := vault.Create(root, "only a disposable test", code, code)
	if err != nil {
		t.Fatal(err)
	}
	r, err := v.Import(context.Background(), source)
	v.Lock()
	if err != nil || int(r.Verified) != count {
		t.Fatal(r, err)
	}

	app := &App{folder: root}
	probe := &GalleryProbe{result: make(chan string, 1)}
	finished := make(chan string, 1)
	t.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--inprivate --disable-background-networking")
	err = wails.Run(&options.App{
		Title: "Family Vault test", Width: 1000, Height: 700, StartHidden: true,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{app, probe},
		Windows: &win.Options{WebviewUserDataPath: t.TempDir()},
		OnStartup: func(ctx context.Context) {
			app.startup(ctx)
			// Keep the test window hidden. Use real display topology but simulate
			// fullscreen geometry to avoid taking over the owner's screen.
			app.screen = func(ctx context.Context) (screenState, error) {
				s, err := playbackScreen(ctx)
				s.fullscreen = true
				return s, err
			}
		},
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
			runtime.WindowExecJS(ctx, fmt.Sprintf("window.testModels=%t; window.sampleCount=%d;", models, count)+bridgeCheck)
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
  if(!view.Session || Number(view.Photos)!==window.sampleCount)throw Error();
  stage="undated filter";
  const page=await api.ListPhotos(view.Session,{From:"",To:"",UndatedOnly:true,IncludeUndated:false},"");
  if(page.Total!==window.sampleCount)throw Error();
  const id=page.Items.find(p=>p.Name==="trial.png").ID;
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
  stage="consent";
  if((await api.FaceIndex(view.Session,"status")).Enabled)throw Error();
  async function mustReject(fn) {
    try { await fn(); } catch { return; }
    throw Error();
  }
  await mustReject(()=>api.FaceIndex(view.Session,"next"));
  await mustReject(()=>api.ChooseReference(view.Session,id));
  if(window.testModels){
    stage="enable embedded models";
    if(!(await api.FaceIndex(view.Session,"enable")).Enabled)throw Error();
    stage="process photos";
    let progress;
    for(let i=1;i<=page.Total;i++){
      progress=await api.FaceIndex(view.Session,"next");
      if(progress.Done!==i||progress.Failed!==0)throw Error();
    }
    if(progress.NoFaces!==1)throw Error();
    stage="reject blank reference";
    await mustReject(()=>api.ChooseReference(view.Session,id));
    if(page.Total>1){
      stage="choose group face";
      const group=page.Items.find(p=>p.Name==="group.png");
      const ref=await api.ChooseReference(view.Session,group.ID);
      if(ref.Choices.length!==2||!ref.Image.Data||JSON.stringify(ref).includes("Vector"))throw Error();
      const query={Face:ref.Choices[0].Handle,IncludeUndated:true};
      stage="rank results";
      const list=()=>api.ListPhotos(view.Session,query,"");
      const matches=await list();
      if(matches.Total!==2||!matches.Items[0].Match.W)throw Error();
      stage="dismiss result";
      await api.WrongPerson(view.Session,query.Face,matches.Items[0].ID);
      if((await list()).Total!==1)throw Error();
      stage="discard reference";
      await api.ClearReference(view.Session);
      await mustReject(list);
    }
    stage="remove index";
    const disabled=await api.FaceIndex(view.Session,"disable");
    if(disabled.Enabled||disabled.Done!==0)throw Error();
  }
  stage="fullscreen API";
  if(typeof window.runtime.WindowFullscreen!=="function"||typeof window.runtime.WindowUnfullscreen!=="function")throw Error();
  if(typeof (await window.runtime.WindowIsFullscreen())!=="boolean")throw Error();
  stage="private review";
  const session=view.Session;
  const edit=(action,photo="")=>api.Review(session,action,photo);
  if((await edit("list")).length!==0)throw Error();
  await mustReject(()=>api.PrepareShow(session));
  if((await edit("add",id)).length!==1)throw Error();
  await mustReject(()=>edit("add",id));
  if(page.Total>1){
    const other=page.Items.find(p=>p.ID!==id);
    await api.ReadPhoto(session,other.ID,false);
    await mustReject(()=>edit("add",other.ID));
    await api.ReadPhoto(session,other.ID,true);
    const pair=await edit("add",other.ID);
    if(pair.length!==2)throw Error();
    await edit("earlier",pair[1].ID);
  }
  stage="screen confirmation";
  const stale=await api.PrepareShow(session);
  await edit("sort");
  await mustReject(()=>api.StartShow(session,stale.Ticket,5));
  const target=await api.PrepareShow(session);
  if(!target.Label)throw Error();
  stage="play approved sequence";
  const first=await api.StartShow(session,target.Ticket,5);
  if(first.Number!==1||first.Total!==Math.min(2,page.Total)||!first.Image.Data||first.Seconds!==5||JSON.stringify(first).includes("trial.png"))throw Error();
  stage="reject private reads during show";
  await mustReject(()=>api.ReadPhoto(session,id,true));
  await mustReject(()=>api.ListPhotos(session,{IncludeUndated:true},""));
  await mustReject(()=>edit("list"));
  await mustReject(()=>api.FaceIndex(session,"status"));
  stage="pause and step";
  await api.PauseShow(session,true);
  if(first.Total===2){
    if((await api.Step(session,1)).Number!==2)throw Error();
    if((await api.Step(session,-1)).Number!==1)throw Error();
    await api.Step(session,1);
  }
  await api.PauseShow(session,false);
  stage="lock on completion";
  await mustReject(()=>api.Step(session,1));
  await mustReject(()=>api.ReadPhoto(view.Session,id,false));
  await mustReject(()=>api.FaceIndex(view.Session,"status"));
  stage="ok";
 }finally{
  await window.go.main.GalleryProbe.Finish(stage);
 }
})()`
