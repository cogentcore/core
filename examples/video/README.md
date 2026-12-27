# Video Example

A simple video player: it plays [deer.mp4](deer.mp4) at the start, and the Open button in the toolbar opens another video file (not on the web, where apps can't open files of the user by path).

TODO: add ability to download from web url.

It plays on desktop (with FFmpeg 9; see the video package) and on the web, with `core run js` or `core run web`, where [core.toml](core.toml) has the video served with the app (`Web.Files`), which the browser plays from its relative URL.

* [deer.mp4](deer.mp4) is a snippet of https://www.pexels.com/video/deer-grazing-in-the-field-7335475/
