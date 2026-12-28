package main

import (
	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/video"
)

// extensions are the extensions of the video files that can be opened.
const extensions = ".mp4,.m4v,.mov,.webm,.mkv,.avi,.mpg,.mpeg,.ogv"

func main() {
	b := core.NewBody("Video Example")
	v := video.NewVideo(b)
	// the standard controls, shown when the mouse is over the video
	// (those of the browser on the web)
	v.Controls = true
	// v.Rotation = -90
	v.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
	})

	// open plays the given video file from the start; the button shows
	// the error if it can't.
	open := func(filename core.Filename) error {
		if err := v.Open(string(filename)); err != nil {
			return err
		}
		return v.Play(0, 0)
	}
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(func(p *tree.Plan) {
			// apps on the web can't open the files of the user by path
			if core.TheApp.Platform() == system.Web {
				return
			}
			tree.Add(p, func(w *core.FuncButton) {
				w.SetFunc(open).SetText("Open").SetIcon(icons.Open)
				w.SetTooltip("Open a video file and play it")
				w.Args[0].SetTag(`extension:"` + extensions + `"`)
				if v.Media != nil {
					w.Args[0].SetValue(core.Filename(v.Media.Path)) // start in its directory
				}
			})
		})
	})

	errors.Log(v.Open("deer.mp4"))
	v.OnShow(func(e events.Event) {
		v.Play(0, 0)
	})
	b.RunMainWindow()
}
