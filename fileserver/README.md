# go-http/v4/fileserver

There are many Go HTTP file server tools. This one is mine.


## Tools

```
$> make cli
go build -mod vendor -ldflags="-s -w" -o bin/fileserver cmd/fileserver/main.go
```

### fileserver

```
$> ./bin/fileserver -h
Usage of ./bin/fileserver:
  -cors-origins string
    	A comma-separated of origins to allow CORS requests from. Required if -enable-cors is set.
  -enable-cors
    	Enable CORS headers on responses.
  -enable-gzip
    	Enable gzip-ed responses.
  -mimetype value
    	One or more key=value pairs mapping a file extension to a specific content (or mime) type to assign for that request
  -prefix string
    	A prefix to append to URL to serve requests from.
  -root string
    	A valid path to serve files from.
  -server-uri string
    	A valid aaronland/go-http-server URI. Registered schemes are: HTTP,HTTPS,LAMBDA,MKCERT,TLS. (default "http://localhost:8080")
```

#### Example

```
$> make debug
fileserver -root ./www \
	-mimetype js=text/javascript \
	-mimetype wasm=application/wasm \
	-enable-cors \
	-cors-origins http://localhost:8080
	
2025/02/21 11:30:54 Serving ./www and listening for requests on http://localhost:8080
```

#### Safe defaults

Files are served from `-root` only. Paths that escape the root (including through symlinks), dotfiles and dot-directories (such as `.git` and `.env`), and directories without an `index.html` (no directory listings) all return a 404. `-enable-cors` requires `-cors-origins`; there is no wildcard default.