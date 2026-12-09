package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/api"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/auth"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/persist"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/domain/product"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/domain/customer"
	"github.com/yecharlot/per-app-alset-sales-hub/internal/domain/sale"
)

func main() {
	store := persist.NewMemoryStore()
	productEntity := product.New(store)
	customerEntity := customer.New(store)
	saleEntity := sale.New(store)

	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
		"product": productEntity.Read,
		"customer": customerEntity.Read,
		"sale": saleEntity.Read,
		},
		Tx: map[string]api.TransitionFunc{
		"product/list": productEntity.List,
		"product/update": productEntity.Update,
		"product/adjuststock": productEntity.AdjustStock,
		"product/archive": productEntity.Archive,
		"customer/register": customerEntity.Register,
		"customer/update": customerEntity.Update,
		"sale/create": saleEntity.Create,
		"sale/confirm": saleEntity.Confirm,
		"sale/deliver": saleEntity.Deliver,
		"sale/cancel": saleEntity.Cancel,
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
