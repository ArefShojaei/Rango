package http

import "github.com/ArefShojaei/Rango/internal/http/server"

type Server struct {
	Host string
	Port int
}

func (s *Server) Start() {
	server.New(s.Host, s.Port)
}