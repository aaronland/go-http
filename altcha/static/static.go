// Package static contains the embedded browser assets for the ALTCHA challenge page. "altcha.min.js" is
// version 3.9.2 of the ALTCHA widget (https://github.com/altcha-org/altcha), distributed under the MIT
// license in "altcha.LICENSE.txt".
package static

import (
	"embed"
)

// FS is the embedded filesystem containing the challenge page assets.
//
//go:embed *.js *.css *.txt
var FS embed.FS
