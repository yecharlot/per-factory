package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-latati-catalog/internal/api"
	"github.com/yecharlot/per-app-latati-catalog/internal/auth"
	"github.com/yecharlot/per-app-latati-catalog/internal/persist"
	"github.com/yecharlot/per-app-latati-catalog/internal/domain/product"
	"github.com/yecharlot/per-app-latati-catalog/internal/domain/order"
)

func main() {
	store := persist.NewMemoryStore()
	productEntity := product.New(store)
	orderEntity := order.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"product": productEntity.Read,
		"order": orderEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"product/publish": productEntity.Publish,
		"product/marksold": productEntity.MarkSold,
		"product/adjuststock": productEntity.AdjustStock,
		"order/place": orderEntity.Place,
		"order/fulfill": orderEntity.Fulfill,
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
