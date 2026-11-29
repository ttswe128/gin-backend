package router

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ttswe128/gin-backend/internal/apperror"
	"github.com/ttswe128/gin-backend/internal/handler"
	"github.com/ttswe128/gin-backend/internal/middleware"
)

type Deps struct {
	Logger         *slog.Logger
	Metrics        middleware.RequestObserver
	MetricsHandler http.Handler
	Products       *handler.ProductHandler
	Categories     *handler.CategoryProductHandler
	Health         *handler.HealthHandler
}

func New(d Deps) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true

	r.Use(middleware.Metrics(d.Metrics))
	if d.Logger.Enabled(context.Background(), slog.LevelInfo) {
		r.Use(middleware.RequestLogging(d.Logger))
	}
	r.Use(middleware.Recovery(d.Logger), middleware.ErrorHandler(d.Logger))

	r.NoRoute(func(c *gin.Context) {
		_ = c.Error(&apperror.HTTPError{Status: http.StatusNotFound, Title: "Not Found",
			Detail: "No route for " + c.Request.Method + " " + c.Request.URL.Path})
	})
	r.NoMethod(func(c *gin.Context) {
		_ = c.Error(&apperror.HTTPError{Status: http.StatusMethodNotAllowed, Title: "Method Not Allowed",
			Detail: "Method " + c.Request.Method + " is not allowed for " + c.Request.URL.Path})
	})

	api := r.Group("/api")
	{
		products := api.Group("/products")
		products.GET("", d.Products.ListProducts)
		products.POST("", d.Products.CreateProduct)
		products.GET("/:id", d.Products.GetProduct)
		products.PUT("/:id", d.Products.UpdateProduct)
		products.DELETE("/:id", d.Products.DeleteProduct)

		categories := api.Group("/categories")
		categories.GET("/:id/products", d.Categories.ListCategoryProducts)
	}

	r.GET("/health", d.Health.Health)
	r.GET("/health/liveness", d.Health.Up)
	r.GET("/health/readiness", d.Health.Up)
	r.GET("/metrics", gin.WrapH(d.MetricsHandler))

	return r
}
