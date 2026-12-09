package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-nexo-home/internal/api"
	"github.com/yecharlot/per-app-nexo-home/internal/auth"
	"github.com/yecharlot/per-app-nexo-home/internal/persist"
	"github.com/yecharlot/per-app-nexo-home/internal/domain/job"
)

func main() {
	store := persist.NewMemoryStore()
	jobEntity := job.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"job": jobEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"job/open": jobEntity.Open,
		"job/accept": jobEntity.Accept,
		"job/complete": jobEntity.Complete,
		"job/cancel": jobEntity.Cancel,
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
