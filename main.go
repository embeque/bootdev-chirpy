package main

import (
	"net/http"
)

func main() {
	mux := http.ServeMux{}
	mux.HandleFunc("/healthz", handlerReady)
	mux.Handle(
		"/app/",
		http.StripPrefix(
			"/app",
			http.FileServer(
				http.Dir("."),
			),
		),
	)
	server := http.Server{
		Handler: &mux,
		Addr:    ":8080",
	}

	server.ListenAndServe()
}

func handlerReady(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte("OK"))
}
