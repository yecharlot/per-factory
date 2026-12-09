package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-wallet-light/internal/api"
	"github.com/yecharlot/per-app-wallet-light/internal/auth"
	"github.com/yecharlot/per-app-wallet-light/internal/persist"
	"github.com/yecharlot/per-app-wallet-light/internal/domain/account"
)

func main() {
	store := persist.NewMemoryStore()
	accountEntity := account.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"account": accountEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"account/open": accountEntity.Open,
		"account/credit": accountEntity.Credit,
		"account/debit": accountEntity.Debit,
		"account/freeze": accountEntity.Freeze,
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
