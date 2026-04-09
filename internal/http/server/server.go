package server

import (
	"fmt"
	"github.com/gin-gonic/gin"
)

func New(host string, port int) {
	app := gin.Default()

	SetupRouter(app)

	address := fmt.Sprintf("%s:%d", host, port)

	app.Run(address)
}