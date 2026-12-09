package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/yecharlot/per-app-latati/internal/api"
	"github.com/yecharlot/per-app-latati/internal/persist"
)

func main() {
	store := persist.New()
	srv := &api.Server{Store: store}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("La Tati PER on :" + port + "  UI /  API /api/latati/*")
	log.Fatal(http.ListenAndServe(":"+port, srv.Handler()))
}
