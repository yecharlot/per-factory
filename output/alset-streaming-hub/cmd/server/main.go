package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/api"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/auth"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/persist"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/domain/room"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/domain/session"
)

func main() {
	store := persist.NewMemoryStore()
	roomEntity := room.New(store)
	sessionEntity := session.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"room": roomEntity.Read,
		"session": sessionEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"room/create": roomEntity.Create,
		"room/open": roomEntity.Open,
		"room/close": roomEntity.Close,
		"session/start": sessionEntity.Start,
		"session/pause": sessionEntity.Pause,
		"session/resume": sessionEntity.Resume,
		"session/end": sessionEntity.End,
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
