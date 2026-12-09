package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-ventasplus/internal/api"
	"github.com/yecharlot/per-app-ventasplus/internal/auth"
	"github.com/yecharlot/per-app-ventasplus/internal/persist"
	"github.com/yecharlot/per-app-ventasplus/internal/domain/offer"
	"github.com/yecharlot/per-app-ventasplus/internal/domain/interest"
)

func main() {
	store := persist.NewMemoryStore()
	offerEntity := offer.New(store)
	interestEntity := interest.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"offer": offerEntity.Read,
		"interest": interestEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"offer/draft": offerEntity.Draft,
		"offer/publish": offerEntity.Publish,
		"offer/pause": offerEntity.Pause,
		"offer/close": offerEntity.Close,
		"interest/express": interestEntity.Express,
		"interest/contacted": interestEntity.Contacted,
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
