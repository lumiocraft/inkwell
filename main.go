// inkwell: notes that are plain markdown files in a folder you own.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"
)

var version = "dev"

func main() {
	dir := flag.String("dir", "notes", "folder that holds your .md notes (created if missing)")
	addr := flag.String("addr", "127.0.0.1:8484", "address to listen on (local only by default)")
	open := flag.Bool("open", false, "open the app in your browser")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("inkwell", version)
		return
	}
	st, err := NewStore(*dir)
	if err != nil {
		log.Fatal(err)
	}
	if err := st.Refresh(); err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("inkwell %s: notes in %s\nopen %s\n", version, st.root, url)
	if *open {
		go func() { time.Sleep(300 * time.Millisecond); openBrowser(url) }()
	}
	srv := &http.Server{Handler: NewServer(st), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		exec.Command("open", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}
