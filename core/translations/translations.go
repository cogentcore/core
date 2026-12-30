// Package translations has the translations of the text of the user interface,
// which core translate updates the files of.
package translations

import (
	"embed"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/translate"
)

//go:embed *.json
var files embed.FS

func init() {
	errors.Log(translate.Add(files))
}
