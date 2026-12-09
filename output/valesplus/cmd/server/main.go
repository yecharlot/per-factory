package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-valesplus/internal/api"
	"github.com/yecharlot/per-app-valesplus/internal/auth"
	"github.com/yecharlot/per-app-valesplus/internal/persist"
	"github.com/yecharlot/per-app-valesplus/internal/domain/vale"
)

func main() {
	store := persist.NewMemoryStore()
	valeEntity := vale.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"vale": valeEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"vale/create": valeEntity.Create,
		"vale/publish": valeEntity.Publish,
		"vale/confirm": valeEntity.Confirm,
		"vale/cancel": valeEntity.Cancel,
		},
		ActorFromRequest: auth.ActorFromRequest,
	}
	_ = persist.NewMemoryStore
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("PER factory app listening on :" + port)
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	fs := http.FileServer(http.Dir("web"))
	mux.Handle("/app/", http.StripPrefix("/app/", fs))
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
