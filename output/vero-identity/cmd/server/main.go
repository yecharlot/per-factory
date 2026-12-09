package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-vero-identity/internal/api"
	"github.com/yecharlot/per-app-vero-identity/internal/auth"
	"github.com/yecharlot/per-app-vero-identity/internal/persist"
	"github.com/yecharlot/per-app-vero-identity/internal/domain/profile"
	"github.com/yecharlot/per-app-vero-identity/internal/domain/catalog"
)

func main() {
	store := persist.NewMemoryStore()
	profileEntity := profile.New(store)
	catalogEntity := catalog.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"profile": profileEntity.Read,
		"catalog": catalogEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"profile/publish": profileEntity.Publish,
		"profile/update": profileEntity.Update,
		"profile/archive": profileEntity.Archive,
		"catalog/list": catalogEntity.List,
		"catalog/hide": catalogEntity.Hide,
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
