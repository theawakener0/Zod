package main

import (
	"os"

	"github.com/theawakener0/Zod/lsp"
	"github.com/tliron/glsp/server"
	"github.com/tliron/commonlog"
	_ "github.com/tliron/commonlog/simple"
)

func main()  {
	commonlog.Configure(1, nil)

	s := lsp.NewServer()
	srv := server.NewServer(s.Handler(), "zod-lsp", false)

	if err := srv.RunStdio(); err != nil {
		os.Exit(1)
	}
}
