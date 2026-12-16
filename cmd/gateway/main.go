package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	upstreamValue := os.Getenv("COLPALI_UPSTREAM")
	if upstreamValue == "" {
		upstreamValue = "http://colpali-api:8000"
	}
	upstream, err := url.Parse(upstreamValue)
	if err != nil || upstream.Host == "" {
		log.Fatalf("COLPALI_UPSTREAM: %q", upstreamValue)
	}

	listen := os.Getenv("LISTEN")
	if listen == "" {
		listen = ":8000"
	}

	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.Transport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 3 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("upstream %s %s: %v", r.Method, r.URL.Path, err)
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false
	router.Use(gin.Recovery())
	router.NoRoute(func(c *gin.Context) {
		proxy.ServeHTTP(c.Writer, c.Request)
	})

	fmt.Printf("gin gateway listening on %s, upstream %s\n", listen, upstream)
	if err := router.Run(listen); err != nil {
		log.Fatal(err)
	}
}
