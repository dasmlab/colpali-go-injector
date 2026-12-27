package main

import (
	_ "embed"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"colpali-injector/internal/search"
)

//go:embed page.html
var pageHTML []byte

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
	router.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", pageHTML)
	})
	router.POST("/search", handleSearch)
	router.POST("/drop", handleDrop)
	router.NoRoute(func(c *gin.Context) {
		proxy.ServeHTTP(c.Writer, c.Request)
	})

	fmt.Printf("gin gateway listening on %s, upstream %s\n", listen, upstream)
	if err := router.Run(listen); err != nil {
		log.Fatal(err)
	}
}

func handleSearch(c *gin.Context) {
	var req struct {
		Question string `json:"question"`
		Limit    int    `json:"limit"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	engine, err := search.Open(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	defer engine.Close()
	lists, err := engine.Search(c.Request.Context(), req.Question, req.Limit)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lists)
}

func handleDrop(c *gin.Context) {
	inbox := os.Getenv("INBOX_DIR")
	if inbox == "" {
		inbox = "/inbox"
	}
	file, err := c.FormFile("file")
	if err != nil {
		c.String(http.StatusBadRequest, "drop requires a file")
		return
	}
	name := filepath.Base(file.Filename)
	if name == "." || name == string(filepath.Separator) || strings.HasPrefix(name, ".") {
		c.String(http.StatusBadRequest, "bad file name")
		return
	}
	if err := os.MkdirAll(inbox, 0o775); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	src, err := file.Open()
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	defer src.Close()
	tmp := filepath.Join(inbox, "."+name+".part")
	dst := filepath.Join(inbox, name)
	out, err := os.Create(tmp)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		os.Remove(tmp)
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.String(http.StatusOK, "dropped "+name)
}
