package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-pagos-campo/internal/api"
	"github.com/yecharlot/per-app-pagos-campo/internal/auth"
	"github.com/yecharlot/per-app-pagos-campo/internal/persist"
	"github.com/yecharlot/per-app-pagos-campo/internal/domain/order"
)

func main() {
	store := persist.NewMemoryStore()
	orderEntity := order.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"order": orderEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"order/create": orderEntity.Create,
		"order/assignagent": orderEntity.AssignAgent,
		"order/confirmpaid": orderEntity.ConfirmPaid,
		"order/cancel": orderEntity.Cancel,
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
