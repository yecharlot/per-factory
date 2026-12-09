package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-pulso-cubano/internal/api"
	"github.com/yecharlot/per-app-pulso-cubano/internal/auth"
	"github.com/yecharlot/per-app-pulso-cubano/internal/persist"
	"github.com/yecharlot/per-app-pulso-cubano/internal/domain/signal"
)

func main() {
	store := persist.NewMemoryStore()
	signalEntity := signal.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"signal": signalEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"signal/record": signalEntity.Record,
		"signal/confirm": signalEntity.Confirm,
		"signal/archive": signalEntity.Archive,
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
