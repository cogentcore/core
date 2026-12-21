# pdf

Package pdf reads PDF documents and renders their pages through the Cogent Core rendering system (`paint.Painter`), so a PDF page can be rendered to an image, an SVG, a PDF, or a widget, like any other painting. It is pure Go.

```go
doc, err := pdf.Open("file.pdf")
// the number of pages, and the size of a page in points
n, size := doc.NumPages(), doc.Pages[0].Size()
// render a page with a painter, with a transform
doc.Pages[0].Render(pc, math32.Scale2D(2, 2))
// or scaled to fit a box of the painter
doc.Pages[0].RenderFit(pc, box)
// or to an image (2 = 144 dpi), an SVG, or a PDF
img := doc.Pages[0].RenderImage(2)
```

The `pdfcore.Viewer` widget shows the pages of a document, with `MakeToolbar` for a toolbar to open a file and go through its pages; see `examples/pdf`.

## pdf cli

```sh
go install cogentcore.org/core/pdf/cmd/pdf@main
# Render the first page of a pdf file to file.png at 144 dpi
pdf file.pdf
# Render page 3 to an svg file (or .pdf, .png, .jpg)
pdf file.pdf -page 3 -o page3.svg
# Print the number of pages and their sizes
pdf info file.pdf
```

## Supported

* Files: cross-reference tables and streams, hybrid files, object streams, incremental updates, and recovery of damaged files by scanning for objects. Encrypted files with an empty user password (the standard security handler, RC4 and AES, revisions 2 to 6).
* Filters: Flate, LZW, ASCIIHex, ASCII85, RunLength (with PNG and TIFF predictors), DCT (JPEG), CCITT fax, JBIG2 (generic regions, with arithmetic or MMR coding), and JPX (JPEG 2000: JP2 files and codestreams, all Part 1 coding options, palettes, opacity channels with SMaskInData).
* Graphics: paths, fill and stroke (with dashes, caps, joins), clipping, the graphics state and ExtGState (line style, constant alpha), form XObjects, images (with soft masks, stencil masks, color key masks, and Decode arrays), and inline images.
* Color spaces: Device Gray/RGB/CMYK, CalGray, CalRGB, Lab, ICCBased (by its alternate), Indexed, Separation and DeviceN (with tint transform functions of all types, including PostScript calculator functions), and Pattern.
* Shadings: axial and radial shadings (as gradients), in `sh` and in shading patterns; tiling patterns (rendered to a tile image).
* Text: all text render modes (including clipping), and fonts drawn as glyph outlines: embedded TrueType, OpenType, CFF (including CID-keyed), Type 1, and Type 3 fonts; simple font encodings (standard, Differences) and composite fonts (Identity CMaps, embedded CMaps, CIDToGIDMap, ToUnicode). Fonts that are not embedded are drawn with Noto Sans, Latin Modern Roman, or Roboto Mono, scaled to the widths of the PDF (the standard 14 fonts use the widths of the Adobe font metrics).

## Not supported

* JBIG2 symbol dictionaries and text, halftone and refinement regions; JPEG 2000 progression order changes (POC markers).
* Shading types 1 (function-based) and 4 to 7 (meshes); the Extend of axial and radial shadings (always padded).
* Blend modes, soft masks in the graphics state, transparency groups (isolated and knockout), and overprint.
* Optional content (layers are all shown), annotations and form fields (their appearances are not drawn), and vertical writing.
* Predefined CJK CMaps other than Identity (text is mapped through the ToUnicode map of the font when there is one).
* Passwords: encrypted files with a non-empty user password give `ErrPassword`.
* Text is drawn as paths, so SVG and PDF output does not have selectable text.
* Images are drawn with bilinear interpolation (as by `paint`), regardless of their Interpolate flag, so small upscaled images are smooth instead of sharp.

A `Document` must not be used concurrently, as rendering caches decoded objects and fonts.
