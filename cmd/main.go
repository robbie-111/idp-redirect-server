package main

import (
	"log"
	"os"

	"github.com/GoogleCloudPlatform/functions-framework-go/funcframework"
	// Blank-import the function package so its init() runs.
	_ "github.com/robbie-111/idp-redirect-server"
)

func main() {
	// Use PORT environment variable, or default to 8080.
	port := "8080"
	if envPort := os.Getenv("PORT"); envPort != "" {
		port = envPort
	}

	// By default, listen on all interfaces. If testing locally, run with
	// LOCAL_ONLY=true to avoid triggering firewall warnings and
	// exposing the server outside of your own machine.
	hostname := ""
	if localOnly := os.Getenv("LOCAL_ONLY"); localOnly == "true" {
		hostname = "127.0.0.1"
	}
	// Address shown in the log. An empty hostname binds all interfaces, so show localhost.
	displayHost := hostname
	if displayHost == "" {
		displayHost = "localhost"
	}
	log.Printf("Serving on http://%s:%s/%s\n", displayHost, port, os.Getenv("FUNCTION_TARGET"))

	if err := funcframework.StartHostPort(hostname, port); err != nil {
		log.Fatalf("funcframework.StartHostPort: %v\n", err)
	}
}
