package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func cmdWebServe(root string, args []string) error {
	fs := flag.NewFlagSet("web-serve", flag.ContinueOnError)
	dir := fs.String("dir", filepath.Join(root, "build", "web-release"), "Directory to serve")
	host := fs.String("host", "127.0.0.1", "Bind host")
	port := fs.Int("port", 8081, "Bind port")
	noCOOP := fs.Bool("no-coop", false, "Disable COOP/COEP cross-origin isolation headers")
	if err := fs.Parse(args); err != nil {
		return err
	}

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	if !fileExists(filepath.Join(absDir, "index.html")) {
		return fmt.Errorf("index.html not found in %s (run `go run ./cmd/tools/build web` first)", absDir)
	}

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           newWebServeHandler(absDir, !*noCOOP),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	fmt.Printf("Serving %s\n", absDir)
	fmt.Printf("Open http://%s/\n", ln.Addr().String())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newWebServeHandler(dir string, coop bool) http.Handler {
	_ = mime.AddExtensionType(".wasm", "application/wasm")
	_ = mime.AddExtensionType(".js", "application/javascript")
	_ = mime.AddExtensionType(".mjs", "application/javascript")
	_ = mime.AddExtensionType(".onnx", "application/octet-stream")
	_ = mime.AddExtensionType(".f32", "application/octet-stream")
	_ = mime.AddExtensionType(".utsp", "application/octet-stream")

	fileServer := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if coop {
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "credentialless")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		}
		fileServer.ServeHTTP(w, r)
	})
}
