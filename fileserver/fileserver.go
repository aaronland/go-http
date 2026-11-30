// Package fileserver provides HTTP handlers and middleware for serving files from a local directory.
package fileserver

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/NYTimes/gziphandler"
	"github.com/rs/cors"
)

// FileServerOptions defines configuration options for the handler returned by NewFileServerHandler.
type FileServerOptions struct {
	// Root is the path of the directory to serve files from.
	Root string
	// EnableCORS is a boolean flag to enable CORS support.
	EnableCORS bool
	// CORSOrigins is the list of origins allowed by CORS requests.
	CORSOrigins []string
	// EnableGzip is a boolean flag to enable gzip compression of responses.
	EnableGzip bool
}

// ContentTypeOptions defines configuration options for the handler returned by NewContentTypeHandler.
type ContentTypeOptions struct {
	// Matches maps file extensions (including the leading ".") to the Content-Type header values to set.
	Matches map[string]string
}

// NewContentTypeHandler returns a middleware handler that sets the "Content-Type" header for requests whose
// URI file extension is a key in 'opts.Matches', before invoking 'next'.
func NewContentTypeHandler(opts *ContentTypeOptions, next http.Handler) (http.Handler, error) {

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		uri := req.URL.Path
		ext := filepath.Ext(uri)

		for re_ext, content_type := range opts.Matches {

			if ext == re_ext {
				rsp.Header().Set("Content-Type", content_type)
				break
			}
		}

		next.ServeHTTP(rsp, req)
	}

	return http.HandlerFunc(fn), nil
}

// NewWithHeadersHandler returns a middleware handler that sets each of the key and value pairs in 'headers'
// as response headers before invoking 'next'.
func NewWithHeadersHandler(headers map[string]string, next http.Handler) (http.Handler, error) {

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		for k, v := range headers {
			rsp.Header().Set(k, v)
		}

		next.ServeHTTP(rsp, req)
	}

	return http.HandlerFunc(fn), nil
}

// NewFileServerHandler returns a handler that serves files from the directory 'opts.Root', optionally
// wrapped with gzip compression and CORS support. It returns an error if 'opts.Root' is not a directory.
func NewFileServerHandler(opts *FileServerOptions) (http.Handler, error) {

	abs_root, err := filepath.Abs(opts.Root)

	if err != nil {
		return nil, err
	}

	info, err := os.Stat(abs_root)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		msg := fmt.Sprintf("Root (%s) is not a directory", abs_root)
		return nil, errors.New(msg)
	}

	root, err := os.OpenRoot(abs_root)

	if err != nil {
		return nil, err
	}

	fs_handler := http.FileServer(http.FS(&safeFS{root: root.FS()}))

	if opts.EnableGzip {
		fs_handler = gziphandler.GzipHandler(fs_handler)
	}

	if opts.EnableCORS {

		origins := make([]string, 0, len(opts.CORSOrigins))

		for _, o := range opts.CORSOrigins {

			o = strings.TrimSpace(o)

			if o != "" {
				origins = append(origins, o)
			}
		}

		if len(origins) == 0 {
			return nil, errors.New("CORS is enabled but no allowed origins were specified")
		}

		c := cors.New(cors.Options{
			AllowedOrigins: origins,
		})

		fs_handler = c.Handler(fs_handler)
	}

	return fs_handler, nil
}

// safeFS wraps a `fs.FS` rooted in an `os.Root` (which refuses paths, including symlinks, that escape the
// root) so that dotfiles and directories without an index.html (which would be listed) are not served.
type safeFS struct {
	root fs.FS
}

func (s *safeFS) Open(name string) (fs.File, error) {

	for _, part := range strings.Split(name, "/") {

		if strings.HasPrefix(part, ".") && part != "." {
			return nil, fs.ErrNotExist
		}
	}

	f, err := s.root.Open(name)

	if err != nil {

		if errors.Is(err, fs.ErrPermission) {
			return nil, err
		}

		// Includes paths that escape the root through a symlink.
		return nil, fs.ErrNotExist
	}

	info, err := f.Stat()

	if err != nil {
		f.Close()
		return nil, err
	}

	if info.IsDir() {

		_, err := fs.Stat(s.root, path.Join(name, "index.html"))

		if err != nil {
			f.Close()
			return nil, fs.ErrNotExist
		}
	}

	return f, nil
}
