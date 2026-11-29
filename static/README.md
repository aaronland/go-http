# go-http/v4/static

Go package for serving embedded static assets. To reference those assets from HTML, use the [rewrite](../rewrite) package (see below).

## Functions

* `StaticAssetsHandler(fs)` and `StaticAssetsHandlerWithPrefix(fs, prefix)` return an `http.Handler` that serves the files in an `fs.FS`. The prefix is removed from the request path before looking up a file.
* `AppendStaticAssetHandlers(mux, fs)` and `AppendStaticAssetHandlersWithPrefix(mux, fs, prefix)` register that handler on an `http.ServeMux` for each file in the `fs.FS`.

## Example

_Error handling omitted for brevity._

```
package main

import (
	"embed"
	"net/http"

	"github.com/aaronland/go-http/v5/rewrite"
	"github.com/aaronland/go-http/v5/static"
)

//go:embed css/*.css javascript/*.js
var static_fs embed.FS

func main() {

	mux := http.NewServeMux()
	static.AppendStaticAssetHandlersWithPrefix(mux, static_fs, "/static")

	// Assets are served under "/static" so include that prefix in the URIs
	// that rewrite appends to the HTML.
	opts := &rewrite.AppendResourcesOptions{
		Stylesheets: []string{"/static/css/app.css"},
		JavaScript:  []string{"/static/javascript/app.js"},
		// AppendJavaScriptAtEOF: true, // add scripts at the end of the document rather than in <head>
	}

	handler := rewrite.AppendResourcesHandler(mux, opts)
	http.ListenAndServe("localhost:8080", handler)
}
```

## See also

* [bootstrap](../bootstrap), which uses this package to serve embedded Bootstrap assets and the `rewrite` package to reference them.
* [rewrite](../rewrite)
* [rollup](../rollup)

