package main

/*
#cgo LDFLAGS: -luser32
#ifndef _WIN32_WINNT
#define _WIN32_WINNT 0x0601
#endif
#include <windows.h>
*/
import "C"

import (
	"context"
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type screenState struct {
	label, layout string
	fullscreen    bool
}

// Wails identifies the current logical monitor. Windows active target
// paths also distinguish mirrored outputs with identical dimensions.
func playbackScreen(ctx context.Context) (screenState, error) {
	screens, err := runtime.ScreenGetAll(ctx)
	if err != nil {
		return screenState{}, errScreen
	}
	var state screenState
	var key strings.Builder
	for i, s := range screens {
		fmt.Fprintf(&key, "%d/%d/%t/%t;", s.Width, s.Height, s.IsPrimary, s.IsCurrent)
		if s.IsCurrent {
			state.label = fmt.Sprintf("Screen %d · %d × %d", i+1, s.Width, s.Height)
			if s.IsPrimary {
				state.label += " · Primary"
			}
		}
	}
	var np, nm C.UINT32
	const active = C.QDC_ONLY_ACTIVE_PATHS
	if state.label == "" || C.GetDisplayConfigBufferSizes(active, &np, &nm) != 0 || np == 0 || nm == 0 || np > 1024 || nm > 4096 {
		return screenState{}, errScreen
	}
	paths := make([]C.DISPLAYCONFIG_PATH_INFO, np)
	modes := make([]C.DISPLAYCONFIG_MODE_INFO, nm)
	if C.QueryDisplayConfig(active, &np, &paths[0], &nm, &modes[0], nil) != 0 || np == 0 {
		return screenState{}, errScreen
	}
	for _, p := range paths[:np] {
		t := p.targetInfo
		fmt.Fprintf(&key, "%d/%d/%d/%d/%d;", t.adapterId.HighPart, t.adapterId.LowPart, p.sourceInfo.id, t.id, t.rotation)
	}
	if int(np) > len(screens) {
		state.label += " · Mirroring active"
	}
	state.layout = key.String()
	state.fullscreen = runtime.WindowIsFullscreen(ctx)
	return state, nil
}
