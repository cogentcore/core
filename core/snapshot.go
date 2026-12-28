// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/events"
	"cogentcore.org/core/paint"
)

// SaveSnapshot saves a snapshot of the scene, as it is currently
// rendered, in the given format: "png", "svg", or "pdf", to a file in
// the app data directory ([App.AppDataDir]) named after the scene and
// the current time. It returns the file name.
func (sc *Scene) SaveSnapshot(format string) (string, error) {
	scnm := strings.ReplaceAll(strings.ReplaceAll(strcase.ToKebab(sc.Name), "/", "-"), "•", "-")
	dstr := time.Now().Format(time.DateOnly + "-" + "15-04-05")
	fnm := filepath.Join(TheApp.AppDataDir(), "screenshot-"+scnm+"-"+dstr+"."+format)
	if format == "png" {
		img := sc.snapshotImage()
		if img == nil {
			return "", errors.New("Save snapshot: no render image")
		}
		return fnm, imagex.Save(img, fnm)
	}
	// the svg and pdf renderers render the scene again, from the start
	sc.RenderWidget()
	rend := sc.Painter.RenderDone()
	var src []byte
	switch format {
	case "svg":
		src = paint.NewSVGRenderer(sc.Painter.Size).Render(rend).Source()
	case "pdf":
		src = paint.NewPDFRenderer(sc.Painter.Size, &sc.Painter.Context().Style.UnitContext).Render(rend).Source()
	default:
		return "", fmt.Errorf("Save snapshot: unknown format %q", format)
	}
	err := os.WriteFile(fnm, src, 0666)
	sc.SetScene(sc)
	sc.Update()
	return fnm, err
}

// snapshotMenu adds the buttons for saving a snapshot of the scene
// in each format to the given menu, which open the saved file
// (downloading it on web).
func (sc *Scene) snapshotMenu(m *Scene) {
	for _, format := range []string{"PNG", "PDF", "SVG"} {
		NewButton(m).SetText(format).SetTooltip("Save a snapshot of the window as " + format + " and open it").
			OnClick(func(e events.Event) {
				fnm, err := sc.SaveSnapshot(strings.ToLower(format))
				if err != nil {
					ErrorSnackbar(sc, err, "Error saving snapshot")
					return
				}
				MessageSnackbar(sc, "Saved snapshot to: "+fnm)
				if af, err := filepath.Abs(fnm); err == nil {
					TheApp.OpenURL(fsx.FileURL(af))
				}
			})
	}
}

// snapshotImage returns the image of the scene as it is rendered, or nil if
// there is none.
func (sc *Scene) snapshotImage() image.Image {
	if img := sc.Renderer.Image(); img != nil {
		return img
	}
	// On the web, the scene is drawn directly in the page.
	img := grabRenderFrom(sc)
	sc.Update()
	if img == nil { // not a nil pointer in the interface
		return nil
	}
	return img
}
