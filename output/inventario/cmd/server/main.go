package main

import (
	"context"
	"fmt"
	"github.com/yecharlot/per-app-inventario/internal/api"
	"github.com/yecharlot/per-app-inventario/internal/auth"
	"github.com/yecharlot/per-app-inventario/internal/domain/inventory"
	"github.com/yecharlot/per-app-inventario/internal/persist"
	"log"
	"net/http"
	"os"
)

func main() {
	store := persist.NewMemoryStore()
	inventoryEntity := inventory.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
			"inventory": inventoryEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
			"inventory/receive":  inventoryEntity.Receive,
			"inventory/dispatch": inventoryEntity.Dispatch,
			"inventory/adjust":   inventoryEntity.Adjust,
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
