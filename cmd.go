// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command core provides command line tools for developing apps
// and libraries using the Cogent Core framework.
package main

import (
	"cogentcore.org/core/cli"
	"cogentcore.org/core/cmd"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/generate"
)

func main() {
	opts := cli.DefaultOptions("Cogent Core", "Command line tools for developing apps and libraries using the Cogent Core framework.")
	if uf := config.UserFile(); uf != "" {
		opts.UserFiles = []string{uf} // (overridden by the files of the project)
	}
	opts.DefaultFiles = []string{"core.toml"}
	opts.SearchUp = true
	cmd.SetFFmpegEnv() // the FFmpeg of core setup -video, for building apps with video
	cli.Run(opts, &config.Config{}, cmd.Setup, cmd.Build, cmd.Run, cmd.Test, cmd.Pack, cmd.Install, generate.Generate, cmd.Changed, cmd.Pull, cmd.Log, cmd.Release, cmd.NextRelease, cmd.Update, cmd.FontAdd, cmd.Translate)
}
