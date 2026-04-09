package server

import "github.com/gin-gonic/gin"

func SetupRouter(router *gin.Engine) {
	router.GET("/", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{
			"message" : "OK",
		})
	})
}