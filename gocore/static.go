package gocore

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// sourceMapsHidden serves a directory without its source maps: a build's *.map files carry the original source,
// which a release keeps for reading a minified stack but never hands to a browser.
type sourceMapsHidden struct{ files http.FileSystem }

func (h sourceMapsHidden) Open(name string) (http.File, error) {
	if strings.HasSuffix(name, ".map") {
		return nil, fs.ErrNotExist
	}

	return h.files.Open(name) //nolint:wrapcheck // http.FileSystem's own error, read by http.FileServer
}

// serveStatic mounts the directory at the URL prefix. A file that is not there (a directory, a source map) is a 404 of
// its own: gin's StaticFS would hand it to the NoRoute handler, and the SPA shell would answer a missing script with a
// page and 200, which Safari does not take for a failed import (no reload to the new build after a deploy).
func serveStatic(engine *gin.Engine, prefix, dir string) {
	files := sourceMapsHidden{files: gin.Dir(dir, false)}
	prefix = strings.TrimRight(prefix, "/")
	server := http.StripPrefix(prefix, http.FileServer(files))

	handle := func(ctx *gin.Context) {
		file, err := files.Open(ctx.Param("filepath"))
		if err != nil {
			http.NotFound(ctx.Writer, ctx.Request)

			return
		}

		info, err := file.Stat()
		_ = file.Close()

		if err != nil || info.IsDir() {
			http.NotFound(ctx.Writer, ctx.Request)

			return
		}

		server.ServeHTTP(ctx.Writer, ctx.Request)
	}

	pattern := prefix + "/*filepath"
	engine.GET(pattern, handle)
	engine.HEAD(pattern, handle)
}
