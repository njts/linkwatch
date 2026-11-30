package main

import (
	"io/ioutil"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// NewRouter builds the HTTP API. /api/status is public; adding targets and
// running checks need a "write" token, the CSV export a "read" token.
func NewRouter(store *Store, checker *Checker, secret []byte, exportDir string) *gin.Engine {
	r := gin.Default()

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api")

	api.GET("/status", func(c *gin.Context) {
		targets := store.Targets()
		status := make([]gin.H, 0, len(targets))
		for _, t := range targets {
			entry := gin.H{"name": t.Name, "url": t.URL, "checked": false}
			if res, ok := store.Latest(t.Name); ok {
				entry["checked"] = true
				entry["up"] = res.Up
				entry["status_code"] = res.StatusCode
				entry["latency_ms"] = res.LatencyMS
				entry["title"] = res.Title
				entry["checked_at"] = res.CheckedAt
			}
			status = append(status, entry)
		}
		c.JSON(http.StatusOK, gin.H{"targets": status})
	})

	write := api.Group("", requireToken(secret, "write"))

	write.POST("/targets", func(c *gin.Context) {
		var t Target
		if err := c.ShouldBindJSON(&t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if !store.AddTarget(t) {
			c.JSON(http.StatusConflict, gin.H{"error": "target " + t.Name + " already exists"})
			return
		}
		log.Printf("target %q (%s) added by %s from %s", t.Name, t.URL, c.GetString("subject"), c.ClientIP())
		c.JSON(http.StatusCreated, t)
	})

	write.POST("/checks", func(c *gin.Context) {
		results := checker.CheckAll(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"results": results})
	})

	read := api.Group("", requireToken(secret, "read"))

	read.GET("/export", func(c *gin.Context) {
		f, err := ioutil.TempFile(exportDir, "export-*.csv")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot create export file"})
			return
		}
		defer os.Remove(f.Name())

		err = store.WriteCSV(f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot write export file"})
			return
		}

		name := c.DefaultQuery("name", "linkwatch-results") + ".csv"
		c.FileAttachment(f.Name(), name)
	})

	return r
}
