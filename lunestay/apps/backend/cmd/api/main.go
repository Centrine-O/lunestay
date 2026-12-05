package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	// Simple health check endpoint
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Lunestay backend is alive! 🚀\nDatabase not connected yet.")
	})

	fmt.Println("Starting Lunestay backend on :8080...")
	log.Fatal(http.ListenAndServe(":8080", nil))
}