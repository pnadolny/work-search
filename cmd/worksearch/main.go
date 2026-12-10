// Command worksearch serves the local job-application log.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"work-search/internal/store"
	"work-search/internal/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "listen address")
	dbPath := flag.String("db", "data/worksearch.db", "SQLite database file")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o755); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	srv, err := web.New(st)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Work Search at http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
